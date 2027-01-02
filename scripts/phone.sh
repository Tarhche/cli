#!/bin/sh
# phone.sh builds a phone app into bin/ from wails.yaml, with wails3: for
# Android an APK to install and an AAB for Google Play, and for iOS an app for
# the Simulator, which needs a Mac with Xcode. An Android app is signed with
# the key called tarhche in ANDROID_KEYSTORE_FILE, which
# ANDROID_KEYSTORE_PASSWORD opens, and without them with one made for this
# build alone: Android installs nothing unsigned, and no build over one signed
# with another key.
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
# phone takes three numbers for one, and the app itself says all of it. Android
# compares one number: 1002003 for 1.2.3.
kept=$(mktemp -d)
cp wails.yaml "$kept/"
trap 'cp "$kept/wails.yaml" wails.yaml; rm -rf "$kept"' EXIT

numbers=$(printf '%s' "$version" | sed -nE 's/^([0-9]+\.[0-9]+\.[0-9]+).*/\1/p')
code=$(printf '%s' "${numbers:-0.0.1}" | awk -F. '{ print $1 * 1000000 + $2 * 1000 + $3 }')
sed -e "s|^  version: .*|  version: ${numbers:-0.0.0}|" \
	-e "s|^  version_code: .*|  version_code: $code|" \
	-e "s|version\.Version=.*|version.Version=$version|" "$kept/wails.yaml" > wails.yaml

case $platform in
android)
	wails3 package --targets android/arm64 --formats aab

	# wails3 packages what Google Play takes alone, with an icon of its own. The
	# project it does it in packages both, with the app's.
	project=$PWD/.wails/build/default/android-arm64/package/aab
	rm -f "$project"/app/src/main/res/mipmap-*/ic_launcher*
	cp -R build/android/res/. "$project/app/src/main/res/"
	"$project/gradlew" --project-dir "$project" --quiet bundleRelease assembleRelease
	cp "$project/app/build/outputs/bundle/release/app-release.aab" bin/tarhche.aab

	if [ -z "${ANDROID_KEYSTORE_FILE:-}" ]; then
		ANDROID_KEYSTORE_FILE=$kept/key.p12
		ANDROID_KEYSTORE_PASSWORD=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
		export ANDROID_KEYSTORE_PASSWORD

		keytool -genkeypair -storetype PKCS12 -keystore "$ANDROID_KEYSTORE_FILE" \
			-storepass:env ANDROID_KEYSTORE_PASSWORD -alias tarhche \
			-keyalg RSA -keysize 2048 -validity 365 -dname "CN=Tarhche, OU=not for a store"
	fi

	"$ANDROID_HOME/build-tools/36.0.0/apksigner" sign \
		--ks "$ANDROID_KEYSTORE_FILE" --ks-pass env:ANDROID_KEYSTORE_PASSWORD --ks-key-alias tarhche \
		--out bin/tarhche.apk "$project/app/build/outputs/apk/release/app-release-unsigned.apk"
	rm -f bin/tarhche.apk.idsig

	jarsigner -keystore "$ANDROID_KEYSTORE_FILE" -storepass:env ANDROID_KEYSTORE_PASSWORD \
		bin/tarhche.aab tarhche > /dev/null
	;;
ios)
	wails3 build --targets ios/arm64
	;;
*)
	echo "$0: $platform is neither android nor ios" >&2
	exit 2
	;;
esac
