#!/usr/bin/env bash
set -euo pipefail
: "${ANDROID_HOME:?Set ANDROID_HOME to an SDK with Android 36 and build-tools 35.0.0}"
dir=$(cd "$(dirname "$0")" && pwd)
export PATH="$ANDROID_HOME/build-tools/${BUILD_TOOLS:-35.0.0}:$PATH"
lib="$ANDROID_HOME/platforms/android-36/android.jar"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
mkdir classes dex
javac --release 11 -cp "$lib" -d classes "$dir/Reader.java"
jar cf classes.jar -C classes .
d8 --min-api 33 --lib "$lib" --output dex classes.jar
aapt2 link --manifest "$dir/AndroidManifest.xml" -I "$lib" --min-sdk-version 33 --target-sdk-version 36 -o base.apk
zip -q -j base.apk dex/classes.dex
zipalign -f 4 base.apk aligned.apk
# The inspector is a test-only APK. Never include private keys in releases.
umask 077
keytool -genkeypair -alias reader -dname 'CN=Blueitz Test Build' -keyalg RSA -keysize 2048 -validity 10000 -keystore build-key -storepass android -keypass android
apksigner sign --ks build-key --ks-pass pass:android --key-pass pass:android --out reader.apk aligned.apk
apksigner verify reader.apk
cp reader.apk "$dir/reader.apk"
