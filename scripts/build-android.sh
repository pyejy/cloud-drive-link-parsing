#!/usr/bin/env bash
# 在 Windows（Git Bash）上编译安卓 APK（Wails 自带的安卓编译任务只支持 macOS/Linux 主机）。
#
#   scripts/build-android.sh            编译 arm64（手机）+ x86_64（模拟器）合一的正式版 APK
#   scripts/build-android.sh arm64      只编译手机用的 arm64
#
# 需要：Android SDK（默认 %LOCALAPPDATA%\Android\Sdk）、NDK（SDK 的 ndk 目录下最新版本）、
# JDK（默认用 Android Studio 自带的 jbr）。可用 ANDROID_HOME / ANDROID_NDK_HOME / JAVA_HOME 覆盖。
# 签名：设置 ANDROID_KEYSTORE_FILE 等环境变量时用正式证书，否则用本机调试证书（自己安装测试足够）。
set -euo pipefail
cd "$(dirname "$0")/.."

SDK="${ANDROID_HOME:-$(cygpath -m "$LOCALAPPDATA")/Android/Sdk}"
NDK="${ANDROID_NDK_HOME:-$(ls -d "$SDK"/ndk/* 2>/dev/null | sort -V | tail -1)}"
JAVA_HOME="${JAVA_HOME:-D:/AI/Android Studio/jbr}"
MIN_SDK=21
VERSION=$(grep -E '^  version:' build/config.yml | sed -E 's/.*"([^"]+)".*/\1/')

if [ -z "$NDK" ] || [ ! -d "$NDK" ]; then
  echo "找不到 Android NDK（$SDK/ndk）" >&2
  exit 1
fi
TC="$NDK/toolchains/llvm/prebuilt/windows-x86_64/bin"
archs=("${@:-arm64 x86_64}")
read -r -a archs <<< "${archs[*]}"

echo "== 生成安卓入口 overlay"
wails3 android overlay:gen -out build/android/overlay.json -config build/config.yml

echo "== 编译前端"
(cd frontend && npm run build)

for arch in "${archs[@]}"; do
  case "$arch" in
    arm64)  triple=aarch64-linux-android; goarch=arm64; jni=arm64-v8a ;;
    x86_64) triple=x86_64-linux-android;  goarch=amd64; jni=x86_64 ;;
    *) echo "不支持的架构：$arch" >&2; exit 1 ;;
  esac
  echo "== 编译 Go 动态库（$arch）"
  mkdir -p "build/android/app/src/main/jniLibs/$jni"
  CGO_ENABLED=1 GOOS=android GOARCH=$goarch \
    CC="$TC/${triple}${MIN_SDK}-clang.cmd" CXX="$TC/${triple}${MIN_SDK}-clang++.cmd" \
    go build -buildmode=c-shared -overlay build/android/overlay.json \
      -tags production,android -trimpath -buildvcs=false -ldflags="-w -s" \
      -o "build/android/app/src/main/jniLibs/$jni/libwails.so" .
  rm -f "build/android/app/src/main/jniLibs/$jni/libwails.h"
done

# 只打包这次编译的架构
for jni in arm64-v8a x86_64; do
  keep=false
  for arch in "${archs[@]}"; do
    { [ "$arch" = arm64 ] && [ "$jni" = arm64-v8a ]; } && keep=true
    { [ "$arch" = x86_64 ] && [ "$jni" = x86_64 ]; } && keep=true
  done
  $keep || rm -rf "build/android/app/src/main/jniLibs/$jni"
done

# 签名：优先用 build/android/keystore/signing.properties 里的 PanDL 专用证书（不进 Git，务必备份）。
# 同一把证书签出的新版才能覆盖安装旧版；没有这个文件时退回本机调试证书。
SIGN=build/android/keystore/signing.properties
if [ -z "${ANDROID_KEYSTORE_FILE:-}" ] && [ -f "$SIGN" ]; then
  prop() { grep -E "^$1=" "$SIGN" | head -1 | cut -d= -f2- | tr -d '\r'; }
  export ANDROID_KEYSTORE_FILE="$(cygpath -m "$(pwd)/build/android/keystore/$(prop storeFile)")"
  export ANDROID_KEYSTORE_PASSWORD="$(prop storePassword)"
  export ANDROID_KEY_ALIAS="$(prop keyAlias)"
  export ANDROID_KEY_PASSWORD="$(prop keyPassword)"
  echo "== 使用 PanDL 专用签名证书"
else
  echo "== 没有找到 $SIGN，使用本机调试证书签名"
fi

echo "== Gradle 打包"
(cd build/android && JAVA_HOME="$JAVA_HOME" ANDROID_HOME="$SDK" ./gradlew.bat assembleRelease --console=plain)

mkdir -p bin
out="bin/PanDL-$VERSION.apk"
cp build/android/app/build/outputs/apk/release/app-release.apk "$out"
echo "== 完成：$out"
