#!/usr/bin/env bash
# Linux/JDK 17+ / Go >= 1.25. Supply a local org.json JSON-java jar for the JVM (NOT packaged in the app).
set -euo pipefail
: "${JSON_JAR:?Set JSON_JAR to an existing org.json jar}"
HERE="$(cd "$(dirname "$0")" && pwd)"; ROOT="$(cd "$HERE/../.." && pwd)"
SRC="$ROOT/android/app/src/main/java/com/toha/homecloud"
TMPD="$(mktemp -d)"; P=''
cleanup(){ if [ -n "$P" ]; then kill "$P" 2>/dev/null || true; wait "$P" 2>/dev/null || true; fi; rm -rf -- "$TMPD"; }
trap cleanup EXIT
export TMPDIR="$TMPD"
mkdir -p "$TMPD/stubs/android/content" "$TMPD/stubs/com/toha/homecloud" "$TMPD/classes" "$TMPD/realhost"
printf '%s\n' 'package android.content; public class Context {}' > "$TMPD/stubs/android/content/Context.java"
cat > "$TMPD/stubs/com/toha/homecloud/WifiLink.java" <<'JAVA'
package com.toha.homecloud; final class WifiLink implements CloudClient.Link {
 WifiLink(android.content.Context c){} public javax.net.ssl.HttpsURLConnection open(java.net.URL u,String h)throws java.io.IOException{throw new java.io.IOException("no Wi-Fi in JVM");}
}
JAVA
# The JDK compiler module may exist even on JRE images without a javac executable.
java -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -cp "$JSON_JAR" -d "$TMPD/classes" "$TMPD/stubs/android/content/Context.java" "$TMPD/stubs/com/toha/homecloud/WifiLink.java" "$SRC/CloudClient.java" "$HERE/TransportTest.java" "$HERE/RealHostTest.java"
GOCMD="${GO_BIN:-go}"
"$GOCMD" build -o "$TMPD/fixture" "$HERE/fixture.go"
"$TMPD/fixture" "$TMPD/pair1" & P=$!
for i in {1..100}; do if [ -s "$TMPD/pair1" ]; then break; fi; sleep 0.1; done
port="$(head -n1 "$TMPD/pair1")"; port="${port##*:}"
pin="$(tail -n1 "$TMPD/pair1")"
java -cp "$TMPD/classes:$JSON_JAR" com.toha.homecloud.TransportTest "$port" "$pin"
kill "$P"; wait "$P" || true; P=''
cp "$ROOT/host/server.go" "$ROOT/host/server_linux.go" "$ROOT/host/server_publish.go" "$HERE/realhost/fixture.go" "$TMPD/realhost/"
"$GOCMD" build -o "$TMPD/realfixture" "$TMPD/realhost/"*.go
"$TMPD/realfixture" "$TMPD/pair2" & P=$!
for i in {1..100}; do if [ -s "$TMPD/pair2" ]; then break; fi; sleep 0.1; done
java -cp "$TMPD/classes:$JSON_JAR" com.toha.homecloud.RealHostTest "$TMPD/pair2"
