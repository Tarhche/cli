#!/bin/sh
# phone.sh builds a phone app into bin/ from wails.yaml, with wails3: for
# Android an APK to install and an AAB for Google Play, and for iOS an app for
# the Simulator, which needs a Mac with Xcode. An Android app is signed with
# the key that ANDROID_KEYSTORE_FILE, ANDROID_KEYSTORE_PASSWORD,
# ANDROID_KEY_ALIAS and ANDROID_KEY_PASSWORD name, and without them with one
# made for this build alone: Android installs nothing unsigned, and no build
# over another one's key.
#
#   scripts/phone.sh android|ios <version>
set -eu

if [ $# -ne 2 ]; then
	echo "usage: $0 android|ios <version>" >&2
	exit 2
fi

platform=$1
version=${2#v}

cd "$(dirname "$0")/.."

# wails3 reads the version from wails.yaml alone, which is left as it was. A
# phone takes three numbers for one, and the app itself says all of it.
kept=$(mktemp -d)
cp wails.yaml "$kept/"
trap 'cp "$kept/wails.yaml" wails.yaml; rm -rf "$kept"' EXIT

numbers=$(printf '%s' "$version" | sed -nE 's/^([0-9]+\.[0-9]+\.[0-9]+).*/\1/p')
sed -e "s|^  version: .*|  version: ${numbers:-0.0.0}|" \
	-e "s|version\.Version=.*|version.Version=$version|" "$kept/wails.yaml" > wails.yaml

case $platform in
android)
	wails3 package --targets android/arm64 --formats aab

	# wails3 packages what Google Play takes alone, and the project it does it
	# in an APK as well.
	project=$PWD/.wails/build/default/android-arm64/package/aab
	"$project/gradlew" --project-dir "$project" --quiet assembleRelease

	if [ -z "${ANDROID_KEYSTORE_FILE:-}" ]; then
		ANDROID_KEYSTORE_FILE=$kept/key.p12
		ANDROID_KEYSTORE_PASSWORD=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
		ANDROID_KEY_ALIAS=tarhche
		ANDROID_KEY_PASSWORD=$ANDROID_KEYSTORE_PASSWORD
		export ANDROID_KEYSTORE_PASSWORD ANDROID_KEY_PASSWORD

		keytool -genkeypair -storetype PKCS12 -keystore "$ANDROID_KEYSTORE_FILE" \
			-storepass:env ANDROID_KEYSTORE_PASSWORD -alias "$ANDROID_KEY_ALIAS" \
			-keyalg RSA -keysize 2048 -validity 365 -dname "CN=Tarhche, OU=not for a store"
	fi

	"$ANDROID_HOME/build-tools/36.0.0/apksigner" sign \
		--ks "$ANDROID_KEYSTORE_FILE" --ks-pass env:ANDROID_KEYSTORE_PASSWORD \
		--ks-key-alias "$ANDROID_KEY_ALIAS" --key-pass env:ANDROID_KEY_PASSWORD \
		--out bin/tarhche.apk "$project/app/build/outputs/apk/release/app-release-unsigned.apk"
	rm -f bin/tarhche.apk.idsig

	jarsigner -keystore "$ANDROID_KEYSTORE_FILE" -storepass:env ANDROID_KEYSTORE_PASSWORD \
		-keypass:env ANDROID_KEY_PASSWORD bin/tarhche.aab "$ANDROID_KEY_ALIAS" > /dev/null
	;;
ios)
	wails3 build --targets ios/arm64
	;;
*)
	echo "$0: $platform is neither android nor ios" >&2
	exit 2
	;;
esac
