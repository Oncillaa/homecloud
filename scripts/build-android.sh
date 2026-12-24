#!/usr/bin/env bash
# Requires Google Android SDK Platform 35, Android Build Tools 35.0.0, JDK 17+ and zip.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
APP="$ROOT/android/app"
: "${ANDROID_HOME:?Set ANDROID_HOME to the Android SDK}"
: "${HC_KEYSTORE:?Provide your own private PKCS12 keystore path outside source}"
: "${HC_PASSFILE:?Provide the private password file outside source}"
: "${HC_ALIAS:=homecloud-release}"
: "${OUT:=$PWD/HomeCloud-Android-v1.apk}"
OUT="$(realpath -m "$OUT")"; mkdir -p "$(dirname "$OUT")"
BT="${BUILD_TOOLS_DIR:-$ANDROID_HOME/build-tools/35.0.0}"
SDK="$ANDROID_HOME/platforms/android-35/android.jar"; QR="$APP/libs/zxing-core-3.5.3.jar"
WORK="$(mktemp -d)"; trap 'rm -rf -- "$WORK"' EXIT
cd "$WORK"; mkdir -p gen classes dex
"$BT/aapt2" compile --dir "$APP/src/main/res" -o res.zip
"$BT/aapt2" link -I "$SDK" --manifest "$APP/src/main/AndroidManifest.xml" --min-sdk-version 26 --target-sdk-version 35 --version-code 1 --version-name 1.0 --java gen -A "$APP/src/main/assets" -o base.apk res.zip
find "$APP/src/main/java" gen -type f -name '*.java' -print > sources.txt
java -m jdk.compiler/com.sun.tools.javac.Main -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$SDK:$BT/core-lambda-stubs.jar" -cp "$QR" -d classes @sources.txt
java -m jdk.jartool/sun.tools.jar.Main --create --file classes.jar -C classes .
"$BT/d8" --release --min-api 26 --lib "$SDK" --output dex classes.jar "$QR"
(cd dex && zip -q -0 ../base.apk classes*.dex)
"$BT/zipalign" -f -p 4 base.apk aligned.apk
"$BT/apksigner" sign --ks "$HC_KEYSTORE" --ks-type PKCS12 --ks-key-alias "$HC_ALIAS" --ks-pass "file:$HC_PASSFILE" --v4-signing-enabled false --out "$OUT" aligned.apk
"$BT/apksigner" verify --verbose --print-certs "$OUT"
"$BT/zipalign" -c -p 4 "$OUT"
