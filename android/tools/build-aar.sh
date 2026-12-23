#!/usr/bin/env bash
# Builds android/app/libs/libbox.aar: sing-box libbox + the ./mobile facade, arm64-v8a + x86_64.
# Needs: go, JDK 17 (JDK 24 javac crashes in gomobile), ANDROID_HOME and ANDROID_NDK_HOME.
set -euo pipefail
cd "$(dirname "$0")/../.."
export GOFLAGS=-mod=mod
go install github.com/sagernet/gomobile/cmd/gomobile@v0.1.13
go install github.com/sagernet/gomobile/cmd/gobind@v0.1.13
export PATH="$(go env GOPATH)/bin:$PATH"
tags=with_gvisor,with_quic,with_wireguard,with_utls,with_clash_api,badlinkname,tfogo_checklinkname0
out="$PWD/android/app/libs"; tmp="$(mktemp -d)"; mkdir -p "$out"
for t in arm64 amd64; do
  gomobile bind -o "$tmp/$t.aar" -target "android/$t" -androidapi 24 -javapkg=io.nekohasekai -libname=box \
    -trimpath -tags "$tags" -ldflags "-checklinkname=0" github.com/sagernet/sing-box/experimental/libbox ./mobile
done
# merge: arm64 AAR + the x86_64 native lib from the amd64 AAR
mkdir "$tmp/x" && (cd "$tmp/x" && unzip -q ../amd64.aar "jni/*")
cp "$tmp/arm64.aar" "$out/libbox.aar"
(cd "$tmp/x" && zip -q -r "$out/libbox.aar" jni/x86_64)
echo "built $out/libbox.aar"
