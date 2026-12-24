#!/bin/sh
set -eu
cd "$(dirname "$0")"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT HUP INT TERM
JAR=../app/libs/zxing-core-3.5.3.jar
printf '%s  %s\n' 8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82 "$JAR" | sha256sum -c -
node render-host-qr.cjs "$TMP/host.y"
java -m jdk.compiler/com.sun.tools.javac.Main -cp "$JAR" -d "$TMP" ../app/src/main/java/com/toha/homecloud/QrFrames.java QrSmoke.java
java -cp "$TMP:$JAR" com.toha.homecloud.QrSmoke "$TMP/host.y"
