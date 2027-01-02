#include <jni.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>

#include "android.h"

// What android.content.Intent calls these.
#define ACTION_VIEW "android.intent.action.VIEW"
#define FLAG_GRANT_READ_URI_PERMISSION 0x00000001
#define FLAG_ACTIVITY_NEW_TASK 0x10000000

#define PACKAGE "application/vnd.android.package-archive"

// The phone's Java, and the app as Android knows it: both are there once the
// app has a view, which shown is told of.
static JavaVM *java;
static jobject app;
static int looked;

static pthread_mutex_t guard = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t shown = PTHREAD_COND_INITIALIZER;

// text is a Java string, as one of C's.
static char *text(JNIEnv *env, jstring said) {
	if (said == NULL) {
		return NULL;
	}

	const char *letters = (*env)->GetStringUTFChars(env, said, NULL);
	if (letters == NULL) {
		return NULL;
	}

	char *copy = strdup(letters);
	(*env)->ReleaseStringUTFChars(env, said, letters);

	return copy;
}

// failed says whether Java threw something, and keeps what it said of it.
static int failed(JNIEnv *env, char **failure) {
	jthrowable thrown = (*env)->ExceptionOccurred(env);
	if (thrown == NULL) {
		return 0;
	}

	(*env)->ExceptionClear(env);

	jclass kind = (*env)->GetObjectClass(env, thrown);
	jmethodID say = (*env)->GetMethodID(env, kind, "toString", "()Ljava/lang/String;");
	char *why = text(env, (jstring)(*env)->CallObjectMethod(env, thrown, say));
	(*env)->ExceptionClear(env);

	*failure = why != NULL ? why : strdup("it did not say why");

	return 1;
}

// called is what the method of on that takes nothing answers.
static jobject called(JNIEnv *env, jobject on, const char *name, const char *signature, char **failure) {
	jmethodID method = (*env)->GetMethodID(env, (*env)->GetObjectClass(env, on), name, signature);
	if (failed(env, failure)) {
		return NULL;
	}

	jobject answer = (*env)->CallObjectMethod(env, on, method);

	return failed(env, failure) ? NULL : answer;
}

// keep keeps how Android is reached, of the app's view.
static void keep(JNIEnv *env, jobject view) {
	char *failure = NULL;

	pthread_mutex_lock(&guard);

	if (app == NULL && (*env)->PushLocalFrame(env, 16) == JNI_OK) {
		jobject context = called(env, view, "getContext", "()Landroid/content/Context;", &failure);
		jobject whole = context == NULL ? NULL : called(env, context, "getApplicationContext", "()Landroid/content/Context;", &failure);

		if (whole != NULL && (*env)->GetJavaVM(env, &java) == JNI_OK) {
			app = (*env)->NewGlobalRef(env, whole);
		}

		(*env)->PopLocalFrame(env, NULL);
	}

	looked = 1;
	pthread_cond_broadcast(&shown);
	pthread_mutex_unlock(&guard);

	free(failure);
}

// __wrap_wailsuiAttach is called in place of wailsuiAttach, the function of
// Wails' that Java hands the app's view to as soon as there is one (the
// linker sees to that: phone_android.go). Wails keeps how Java is reached to
// itself, and JNI_OnLoad, which Java tells it, is that of a library it uses.
void __real_wailsuiAttach(JNIEnv *env, jobject view);

void __wrap_wailsuiAttach(JNIEnv *env, jobject view) {
	keep(env, view);
	__real_wailsuiAttach(env, view);
}

// entered is Java for this thread, once the app has a view, and sets joined
// when it was none of its before: left undoes that.
static JNIEnv *entered(int *joined) {
	JNIEnv *env = NULL;

	*joined = 0;

	pthread_mutex_lock(&guard);
	while (!looked) {
		pthread_cond_wait(&shown, &guard);
	}
	pthread_mutex_unlock(&guard);

	if (app == NULL) {
		return NULL;
	}

	if ((*java)->GetEnv(java, (void **)&env, JNI_VERSION_1_6) == JNI_OK) {
		return env;
	}

	if ((*java)->AttachCurrentThread(java, &env, NULL) != JNI_OK) {
		return NULL;
	}

	*joined = 1;

	return env;
}

static void left(int joined) {
	if (joined) {
		(*java)->DetachCurrentThread(java);
	}
}

static char *cache(JNIEnv *env, char **failure) {
	jobject folder = called(env, app, "getCacheDir", "()Ljava/io/File;", failure);
	if (folder == NULL) {
		return NULL;
	}

	return text(env, (jstring)called(env, folder, "getAbsolutePath", "()Ljava/lang/String;", failure));
}

static char *identifier(JNIEnv *env, char **failure) {
	return text(env, (jstring)called(env, app, "getPackageName", "()Ljava/lang/String;", failure));
}

static void install(JNIEnv *env, const char *address, char **failure) {
	jclass uris = (*env)->FindClass(env, "android/net/Uri");
	jmethodID parse = (*env)->GetStaticMethodID(env, uris, "parse", "(Ljava/lang/String;)Landroid/net/Uri;");
	jobject uri = (*env)->CallStaticObjectMethod(env, uris, parse, (*env)->NewStringUTF(env, address));
	if (failed(env, failure)) {
		return;
	}

	jclass intents = (*env)->FindClass(env, "android/content/Intent");
	jmethodID make = (*env)->GetMethodID(env, intents, "<init>", "(Ljava/lang/String;)V");
	jmethodID of = (*env)->GetMethodID(env, intents, "setDataAndType", "(Landroid/net/Uri;Ljava/lang/String;)Landroid/content/Intent;");
	jmethodID with = (*env)->GetMethodID(env, intents, "addFlags", "(I)Landroid/content/Intent;");

	jobject intent = (*env)->NewObject(env, intents, make, (*env)->NewStringUTF(env, ACTION_VIEW));
	(*env)->CallObjectMethod(env, intent, of, uri, (*env)->NewStringUTF(env, PACKAGE));
	(*env)->CallObjectMethod(env, intent, with, FLAG_GRANT_READ_URI_PERMISSION | FLAG_ACTIVITY_NEW_TASK);
	if (failed(env, failure)) {
		return;
	}

	jmethodID start = (*env)->GetMethodID(env, (*env)->GetObjectClass(env, app), "startActivity", "(Landroid/content/Intent;)V");
	(*env)->CallVoidMethod(env, app, start, intent);
	failed(env, failure);
}

// asked is what ask answers, within Java.
static char *asked(char *(*ask)(JNIEnv *, char **), char **failure) {
	int joined;

	JNIEnv *env = entered(&joined);
	if (env == NULL) {
		*failure = strdup("Java could not be reached");

		return NULL;
	}

	char *answer = NULL;

	if ((*env)->PushLocalFrame(env, 32) == JNI_OK) {
		answer = ask(env, failure);
		(*env)->PopLocalFrame(env, NULL);
	} else {
		failed(env, failure);
	}

	left(joined);

	return answer;
}

char *tarhche_cache(char **failure) {
	return asked(cache, failure);
}

char *tarhche_identifier(char **failure) {
	return asked(identifier, failure);
}

void tarhche_install(const char *address, char **failure) {
	int joined;

	JNIEnv *env = entered(&joined);
	if (env == NULL) {
		*failure = strdup("Java could not be reached");

		return;
	}

	if ((*env)->PushLocalFrame(env, 32) == JNI_OK) {
		install(env, address, failure);
		(*env)->PopLocalFrame(env, NULL);
	} else {
		failed(env, failure);
	}

	left(joined);
}
