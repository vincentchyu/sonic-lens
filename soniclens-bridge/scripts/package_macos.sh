#!/bin/bash
set -euo pipefail

VERSION="${VERSION:-v1.0.1}"
SEMVER="${VERSION#v}"
APP_NAME="Soniclens Bridge"
PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
ROOT_DIR="$(cd "$PROJECT_DIR/.." && pwd)"
DIST_DIR="$ROOT_DIR/dist"
BUILD_DIR="$ROOT_DIR/.derivedData/macOS_release"

echo "=========================================="
echo "🚀 开始打包 $APP_NAME $VERSION for macOS..."
echo "=========================================="

mkdir -p "$DIST_DIR"
rm -rf "$BUILD_DIR"

CODESIGN_IDENTITY="${CODESIGN_IDENTITY:--}"
DEVELOPMENT_TEAM="${DEVELOPMENT_TEAM:-}"
CODE_SIGNING_REQUIRED="NO"
XCODE_SIGN_ARGS=(CODE_SIGN_IDENTITY="$CODESIGN_IDENTITY" CODE_SIGNING_REQUIRED=NO)
if [ "$CODESIGN_IDENTITY" != "-" ]; then
  CODE_SIGNING_REQUIRED="YES"
  XCODE_SIGN_ARGS=(
    CODE_SIGN_IDENTITY="$CODESIGN_IDENTITY"
    CODE_SIGNING_REQUIRED="$CODE_SIGNING_REQUIRED"
    CODE_SIGN_STYLE=Manual
  )
  if [ -n "$DEVELOPMENT_TEAM" ]; then
    XCODE_SIGN_ARGS+=(DEVELOPMENT_TEAM="$DEVELOPMENT_TEAM")
  fi
fi

echo "1. 正在使用 xcodebuild 编译 Universal Release 模式 (${VERSION})..."
if [ "$CODESIGN_IDENTITY" != "-" ]; then
  echo "   -> 使用签名身份: $CODESIGN_IDENTITY (Team: ${DEVELOPMENT_TEAM:-auto})"
else
  echo "   -> 使用 Ad-hoc 签名 (-)"
fi
xcodebuild \
  -project "$PROJECT_DIR/SoniclensBridge.xcodeproj" \
  -scheme SoniclensBridgeMac \
  -configuration Release \
  -destination 'generic/platform=macOS' \
  -derivedDataPath "$BUILD_DIR" \
  ARCHS="arm64 x86_64" \
  ONLY_ACTIVE_ARCH=NO \
  MARKETING_VERSION="$SEMVER" \
  "${XCODE_SIGN_ARGS[@]}" \
  build -quiet

BUILT_APP="$BUILD_DIR/Build/Products/Release/SoniclensBridgeMac.app"

if [ ! -d "$BUILT_APP" ]; then
  echo "❌ 编译失败，未找到构建产物: $BUILT_APP"
  exit 1
fi

echo "2. 正在提取并重命名 App 产物..."
TARGET_APP="$DIST_DIR/$APP_NAME.app"
rm -rf "$TARGET_APP"
cp -R "$BUILT_APP" "$TARGET_APP"

if [ "$CODESIGN_IDENTITY" = "-" ]; then
  echo "   -> 执行 Ad-hoc 深度签名与产物自检..."
  codesign --force --deep --sign - "$TARGET_APP"
else
  echo "   -> 执行证书签名校验 (保留 xcodebuild 签名结果)..."
  if ! codesign --verify --deep --strict "$TARGET_APP" >/dev/null 2>&1; then
    echo "   -> 检测到重签需要，按由内而外顺序重签..."
    MENU_AGENT_APP="$TARGET_APP/Contents/Library/LoginItems/SoniclensMenuAgent.app"
    if [ -d "$MENU_AGENT_APP" ]; then
      codesign --force --sign "$CODESIGN_IDENTITY" --timestamp=none "$MENU_AGENT_APP"
    fi
    codesign --force --sign "$CODESIGN_IDENTITY" --timestamp=none "$TARGET_APP"
  fi
fi
codesign --verify --deep --strict "$TARGET_APP"
LIPO_INFO="$(lipo -info "$TARGET_APP/Contents/MacOS/SoniclensBridgeMac")"
if [[ "$LIPO_INFO" != *"x86_64"* ]] || [[ "$LIPO_INFO" != *"arm64"* ]]; then
  echo "❌ 主程序并非 Universal (arm64 + x86_64): $LIPO_INFO"
  exit 1
fi
if [ ! -f "$TARGET_APP/Contents/Resources/AppIcon.icns" ]; then
  echo "❌ 缺少应用图标: $TARGET_APP/Contents/Resources/AppIcon.icns"
  exit 1
fi
echo "   -> 自检通过 ($LIPO_INFO)"

if [ "${1:-}" = "--app-only" ]; then
  echo "=========================================="
  echo "🎉 App 构建完成（跳过 DMG/ZIP 制作）: $TARGET_APP"
  echo "=========================================="
  exit 0
fi

echo "3. 正在制作 .dmg 安装镜像..."
DMG_NAME="SoniclensBridge-macOS-$VERSION.dmg"
DMG_PATH="$DIST_DIR/$DMG_NAME"
rm -f "$DMG_PATH"

# 创建临时打包目录，放入 App 并创建 Applications 快捷方式链接
TMP_DMG_DIR="$DIST_DIR/_tmp_dmg"
rm -rf "$TMP_DMG_DIR"
mkdir -p "$TMP_DMG_DIR"
cp -R "$TARGET_APP" "$TMP_DMG_DIR/"
ln -s /Applications "$TMP_DMG_DIR/Applications"

hdiutil create \
  -volname "$APP_NAME" \
  -srcfolder "$TMP_DMG_DIR" \
  -ov \
  -format UDZO \
  "$DMG_PATH" -quiet

rm -rf "$TMP_DMG_DIR"

echo "4. 正在制作便携式 .zip 压缩包..."
ZIP_NAME="SoniclensBridge-macOS-$VERSION.zip"
ZIP_PATH="$DIST_DIR/$ZIP_NAME"
rm -f "$ZIP_PATH"

cd "$DIST_DIR"
ditto -c -k --sequesterRsrc --keepParent "$APP_NAME.app" "$ZIP_NAME"

echo "5. 正在计算产物校验和 (SHA-256)..."
(
  cd "$DIST_DIR"
  shasum -a 256 "$DMG_NAME" "$ZIP_NAME" > "$DIST_DIR/checksums.txt"
)

echo "=========================================="
echo "🎉 打包完成！发布产物位于: $DIST_DIR"
echo "  - DMG: $DMG_PATH"
echo "  - ZIP: $ZIP_PATH"
echo "  - Checksums: $DIST_DIR/checksums.txt"
echo "=========================================="
