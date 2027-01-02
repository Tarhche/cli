#ifndef TARHCHE_ANDROID_H
#define TARHCHE_ANDROID_H

// Each says why Android did not do it in failure, which stays NULL when it
// did. What is answered, and failure, are the caller's to free.

// tarhche_cache is the folder of the app's cache.
char *tarhche_cache(char **failure);

// tarhche_identifier is what the app is called to Android.
char *tarhche_identifier(char **failure);

// tarhche_install asks Android to install the package at address, which it
// may read from the app's provider.
void tarhche_install(const char *address, char **failure);

#endif
