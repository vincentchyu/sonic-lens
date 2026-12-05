#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# 通用多架构编译、macOS 打包、GitHub Release 发布与 Homebrew Tap 同步脚本
# 由 macos-homebrew-release 全局技能生成，读取项目根目录 .release.env 驱动
# ==============================================================================

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
CONFIG_FILE="${CONFIG_FILE:-$ROOT_DIR/.release.env}"
SYNC_TAP_SCRIPT="${SYNC_TAP_SCRIPT:-$HOME/.gemini/config/skills/macos-homebrew-release/scripts/sync_homebrew_tap.sh}"

if [ ! -f "$CONFIG_FILE" ]; then
  echo "❌ 未找到发布配置文件: $CONFIG_FILE" >&2
  exit 1
fi

# shellcheck disable=SC1090
source "$CONFIG_FILE"

DIST_DIR="$ROOT_DIR/dist"
BUILD_DIR="$ROOT_DIR/build"
BIN_STAGE_DIR="$ROOT_DIR/.derivedData/release_bins"

VERSION="${VERSION:-${DEFAULT_VERSION:-v0.1.0}}"
REPO="${REPO:?请在 .release.env 中配置 REPO}"
TAP_REPO="${TAP_REPO:-vincentchyu/homebrew-tap}"
CLI_NAME="${CLI_NAME:-$(basename "$REPO")}"
TOKEN="${TOKEN:-$CLI_NAME}"
APP_DISPLAY_NAME="${APP_DISPLAY_NAME:-$TOKEN}"
APP_BUNDLE_NAME="${APP_BUNDLE_NAME:-${APP_DISPLAY_NAME}.app}"

ENABLE_CASK="${ENABLE_CASK:-true}"
ENABLE_FORMULA="${ENABLE_FORMULA:-true}"
ENABLE_LINUX_AMD64="${ENABLE_LINUX_AMD64:-false}"
MACOS_BUILD_TYPE="${MACOS_BUILD_TYPE:-xcodegen}"
CLI_CMD_PKG="${CLI_CMD_PKG:-}"
SIDECAR_CMD_PKG="${SIDECAR_CMD_PKG:-}"
SIDECAR_NAME="${SIDECAR_NAME:-}"
if [ -z "${GO_VERSION_LDFLAGS:-}" ]; then
  GO_VERSION_LDFLAGS='-X main.version={VERSION}'
fi
if [ -z "${DMG_NAME_TEMPLATE:-}" ]; then
  DMG_NAME_TEMPLATE="${APP_DISPLAY_NAME}-macOS-{TAG}.dmg"
fi

BUILD_ONLY=false
SKIP_BUILD=false
SKIP_GITHUB_RELEASE=false
SKIP_TAP=false

usage() {
  cat <<'USAGE'
用法: bash scripts/release.sh [选项]

选项:
  --build-only           仅执行本地多架构构建与打包，不发布 GitHub Release 与 Tap
  --skip-build           复用现有 dist/ 产物跳过编译打包，直接发布 Release 与同步 Tap
  --skip-github-release  跳过 Git Tag 推送与 GitHub Release 上传
  --skip-tap             跳过更新 Homebrew Tap 仓库
  -h, --help             显示帮助信息

环境变量:
  VERSION             发布版本号（默认读取 .release.env 中的 DEFAULT_VERSION）
  CONFIG_FILE         配置文件路径（默认: ./.release.env）
  RELEASE_TITLE       可选 GitHub Release 标题（默认: "${APP_DISPLAY_NAME} ${TAG}"）
  RELEASE_NOTES_FILE  可选 Release Notes Markdown 文件路径
USAGE
}

while [ $# -gt 0 ]; do
  case "$1" in
    --build-only)
      BUILD_ONLY=true
      SKIP_GITHUB_RELEASE=true
      SKIP_TAP=true
      shift
      ;;
    --skip-build)
      SKIP_BUILD=true
      shift
      ;;
    --skip-github-release)
      SKIP_GITHUB_RELEASE=true
      shift
      ;;
    --skip-tap)
      SKIP_TAP=true
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "❌ 未知参数: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

SEMVER="${VERSION#v}"
TAG="v${SEMVER}"

DMG_FILE="$(printf '%s' "$DMG_NAME_TEMPLATE" | sed "s/{TAG}/$TAG/g; s/{VERSION}/$SEMVER/g")"
ZIP_FILE="${DMG_FILE%.dmg}.zip"
ARM64_CLI="${CLI_NAME}-darwin-arm64"
AMD64_CLI="${CLI_NAME}-darwin-amd64"
LINUX_AMD64_CLI="${CLI_NAME}-linux-amd64"

resolve_go_bin() {
  if command -v go >/dev/null 2>&1; then
    command -v go
    return 0
  fi
  if [ -x "$HOME/.asdf/shims/go" ]; then
    echo "$HOME/.asdf/shims/go"
    return 0
  fi
  local latest_asdf
  latest_asdf="$(ls -d "$HOME"/.asdf/installs/golang/*/go/bin/go 2>/dev/null | tail -n 1 || true)"
  if [ -n "$latest_asdf" ] && [ -x "$latest_asdf" ]; then
    echo "$latest_asdf"
    return 0
  fi
  echo "❌ 未找到可用的 Go 编译器" >&2
  exit 1
}

verify_universal() {
  local bin_path="$1"
  local info
  info="$(lipo -info "$bin_path")"
  if [[ "$info" != *"x86_64"* ]] || [[ "$info" != *"arm64"* ]]; then
    echo "❌ 二进制并非 Universal (arm64 + x86_64): $bin_path ($info)" >&2
    exit 1
  fi
}

echo "=========================================="
echo "🚀 ${APP_DISPLAY_NAME} 发布流水线启动 (${TAG})"
echo "   - Repo : ${REPO}"
echo "   - Tap  : ${TAP_REPO}"
echo "   - Type : ${MACOS_BUILD_TYPE}"
echo "=========================================="

ASSETS=()
[ "$ENABLE_CASK" = true ] && ASSETS+=("$DIST_DIR/$DMG_FILE" "$DIST_DIR/$ZIP_FILE")
if [ -n "$CLI_CMD_PKG" ] && [ "$ENABLE_FORMULA" = true ]; then
  ASSETS+=("$DIST_DIR/$ARM64_CLI" "$DIST_DIR/$AMD64_CLI")
  [ "$ENABLE_LINUX_AMD64" = true ] && ASSETS+=("$DIST_DIR/$LINUX_AMD64_CLI")
fi
ASSETS+=("$DIST_DIR/checksums.txt")

if [ "$SKIP_BUILD" = false ]; then
  rm -rf "$DIST_DIR" "$BIN_STAGE_DIR"
  mkdir -p "$DIST_DIR" "$BUILD_DIR" "$BIN_STAGE_DIR"

  # ----------------------------------------------------------------------------
  # 阶段 1: Go 跨架构交叉编译并合成 Universal 二进制 + Ad-hoc 签名
  # ----------------------------------------------------------------------------
  if [ -n "$CLI_CMD_PKG" ] || [ -n "$SIDECAR_CMD_PKG" ]; then
    GO_BIN="$(resolve_go_bin)"
    echo "📦 [1/4] 交叉编译 Go 核心并合成 Universal 二进制 (${GO_BIN})..."

    RAW_LDFLAGS="$(printf '%s' "$GO_VERSION_LDFLAGS" | sed "s/{VERSION}/$SEMVER/g; s/{TAG}/$TAG/g")"
    LDFLAGS="-s -w ${RAW_LDFLAGS}"

    (
      cd "$ROOT_DIR"
      if [ -n "$CLI_CMD_PKG" ]; then
        CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 "$GO_BIN" build -ldflags "$LDFLAGS" -o "$DIST_DIR/$ARM64_CLI" "$CLI_CMD_PKG"
        CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 "$GO_BIN" build -ldflags "$LDFLAGS" -o "$DIST_DIR/$AMD64_CLI" "$CLI_CMD_PKG"
        lipo -create -output "$BUILD_DIR/$CLI_NAME" "$DIST_DIR/$ARM64_CLI" "$DIST_DIR/$AMD64_CLI"
        chmod +x "$BUILD_DIR/$CLI_NAME" "$DIST_DIR/$ARM64_CLI" "$DIST_DIR/$AMD64_CLI"
        codesign --force --sign - "$BUILD_DIR/$CLI_NAME"
        codesign --force --sign - "$DIST_DIR/$ARM64_CLI"
        codesign --force --sign - "$DIST_DIR/$AMD64_CLI"
        verify_universal "$BUILD_DIR/$CLI_NAME"

        if [ "$ENABLE_LINUX_AMD64" = true ]; then
          CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GO_BIN" build -ldflags "$LDFLAGS" -o "$DIST_DIR/$LINUX_AMD64_CLI" "$CLI_CMD_PKG"
          chmod +x "$DIST_DIR/$LINUX_AMD64_CLI"
        fi
      fi

      if [ -n "$SIDECAR_CMD_PKG" ] && [ -n "$SIDECAR_NAME" ]; then
        CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 "$GO_BIN" build -ldflags "$LDFLAGS" -o "$BIN_STAGE_DIR/${SIDECAR_NAME}-arm64" "$SIDECAR_CMD_PKG"
        CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 "$GO_BIN" build -ldflags "$LDFLAGS" -o "$BIN_STAGE_DIR/${SIDECAR_NAME}-amd64" "$SIDECAR_CMD_PKG"
        lipo -create -output "$BUILD_DIR/$SIDECAR_NAME" "$BIN_STAGE_DIR/${SIDECAR_NAME}-arm64" "$BIN_STAGE_DIR/${SIDECAR_NAME}-amd64"
        chmod +x "$BUILD_DIR/$SIDECAR_NAME"
        codesign --force --sign - "$BUILD_DIR/$SIDECAR_NAME"
        verify_universal "$BUILD_DIR/$SIDECAR_NAME"
      fi
    )
    echo "✅ Go Universal 构建与签名校验通过"
  else
    echo "⏭️  [1/4] 无 Go 编译入口，跳过阶段 1"
  fi

  # ----------------------------------------------------------------------------
  # 阶段 2: 打包 macOS Release 应用与分发镜像
  # ----------------------------------------------------------------------------
  if [ "$ENABLE_CASK" = true ] && [ "$MACOS_BUILD_TYPE" != "none" ]; then
    echo "🍏 [2/4] 打包 macOS Release 应用 (${MACOS_BUILD_TYPE})..."
    if [ -n "${MACOS_PACKAGE_SCRIPT:-}" ]; then
      VERSION="${TAG}" bash "$ROOT_DIR/$MACOS_PACKAGE_SCRIPT"
    elif [ -n "${CUSTOM_MACOS_PACKAGE_CMD:-}" ]; then
      (cd "$ROOT_DIR" && VERSION="${TAG}" eval "$CUSTOM_MACOS_PACKAGE_CMD")
    elif [ "$MACOS_BUILD_TYPE" = "xcodegen" ]; then
      PROJ_DIR="$ROOT_DIR/${MACOS_PROJECT_DIR:?请配置 MACOS_PROJECT_DIR}"
      (cd "$PROJ_DIR" && /opt/homebrew/bin/xcodegen generate)
      DERIVED="$ROOT_DIR/.derivedData/macOS_release"
      rm -rf "$DERIVED"
      xcodebuild \
        -project "$PROJ_DIR/${MACOS_SCHEME}.xcodeproj" \
        -scheme "${MACOS_SCHEME}" \
        -configuration Release \
        -destination 'generic/platform=macOS' \
        -derivedDataPath "$DERIVED" \
        ARCHS="arm64 x86_64" \
        ONLY_ACTIVE_ARCH=NO \
        MARKETING_VERSION="$SEMVER" \
        CODE_SIGN_IDENTITY="-" \
        CODE_SIGNING_REQUIRED=NO \
        build -quiet

      BUILT_APP="$(find "$DERIVED/Build/Products/Release" -maxdepth 1 -name '*.app' | head -n 1)"
      TARGET_APP="$DIST_DIR/$APP_BUNDLE_NAME"
      rm -rf "$TARGET_APP"
      cp -R "$BUILT_APP" "$TARGET_APP"

      TMP_DMG="$DIST_DIR/_tmp_dmg"
      rm -rf "$TMP_DMG"
      mkdir -p "$TMP_DMG"
      cp -R "$TARGET_APP" "$TMP_DMG/"
      ln -s /Applications "$TMP_DMG/Applications"
      hdiutil create -volname "$APP_DISPLAY_NAME" -srcfolder "$TMP_DMG" -ov -format UDZO "$DIST_DIR/$DMG_FILE" -quiet
      rm -rf "$TMP_DMG"
      (cd "$DIST_DIR" && ditto -c -k --sequesterRsrc --keepParent "$APP_BUNDLE_NAME" "$ZIP_FILE")
    else
      echo "❌ 未知或未配置打包命令的 MACOS_BUILD_TYPE: $MACOS_BUILD_TYPE" >&2
      exit 1
    fi
  else
    echo "⏭️  [2/4] 跳过 macOS App 打包"
  fi

  # 统一生成 checksums.txt
  CHECKSUM_TARGETS=()
  [ "$ENABLE_CASK" = true ] && CHECKSUM_TARGETS+=("$DMG_FILE" "$ZIP_FILE")
  if [ -n "$CLI_CMD_PKG" ] && [ "$ENABLE_FORMULA" = true ]; then
    CHECKSUM_TARGETS+=("$ARM64_CLI" "$AMD64_CLI")
    [ "$ENABLE_LINUX_AMD64" = true ] && CHECKSUM_TARGETS+=("$LINUX_AMD64_CLI")
  fi

  (
    cd "$DIST_DIR"
    shasum -a 256 "${CHECKSUM_TARGETS[@]}" > checksums.txt
  )
  echo "✅ 分发产物校验和 (dist/checksums.txt):"
  cat "$DIST_DIR/checksums.txt"
else
  echo "⏭️  [1/4 & 2/4] 已跳过编译打包，复用现有 dist/ 产物"
  for asset in "${ASSETS[@]}"; do
    if [ ! -f "$asset" ]; then
      echo "❌ 缺少复用产物: $asset" >&2
      exit 1
    fi
  done
fi

if [ "$BUILD_ONLY" = true ]; then
  echo "=========================================="
  echo "🎉 本地多架构打包完成 (--build-only): $DIST_DIR"
  echo "=========================================="
  exit 0
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

# ------------------------------------------------------------------------------
# 阶段 3: 推送 Git Tag 并逐个串行上传 GitHub Release
# ------------------------------------------------------------------------------
if [ "$SKIP_GITHUB_RELEASE" = false ]; then
  echo "🏷️  [3/4] 推送 Tag ${TAG} 并发布 GitHub Release..."
  (
    cd "$ROOT_DIR"
    if ! git rev-parse "${TAG}" >/dev/null 2>&1; then
      git tag -a "${TAG}" -m "Release ${TAG}"
    fi
    git push origin "${TAG}"
  )

  TITLE_TO_USE="${RELEASE_TITLE:-${APP_DISPLAY_NAME} ${TAG}}"
  NOTES_FILE="$TMP_DIR/release_notes.md"
  if [ -n "${RELEASE_NOTES_FILE:-}" ] && [ -f "${RELEASE_NOTES_FILE}" ]; then
    cp "${RELEASE_NOTES_FILE}" "$NOTES_FILE"
  else
    cat > "$NOTES_FILE" <<EOF
## ${APP_DISPLAY_NAME} ${TAG}

${DESC_CASK}

### Homebrew 安装 / Install via Homebrew

\`\`\`bash
$([ "$ENABLE_CASK" = true ] && echo "brew install --cask ${TAP_REPO%%/*}/tap/${TOKEN}")
$([ "$ENABLE_FORMULA" = true ] && echo "brew install ${TAP_REPO%%/*}/tap/${TOKEN}")
\`\`\`
EOF
  fi

  if gh release view "${TAG}" --repo "${REPO}" >/dev/null 2>&1; then
    gh release edit "${TAG}" --repo "${REPO}" --title "${TITLE_TO_USE}" --notes-file "$NOTES_FILE"
  else
    gh release create "${TAG}" --repo "${REPO}" --title "${TITLE_TO_USE}" --notes-file "$NOTES_FILE"
  fi

  for asset in "${ASSETS[@]}"; do
    echo "  ⬆️  上传资产: $(basename "$asset")"
    gh release upload "${TAG}" "$asset" --repo "${REPO}" --clobber
  done
  echo "✅ GitHub Release 发布成功: https://github.com/${REPO}/releases/tag/${TAG}"
else
  echo "⏭️  [3/4] 已跳过 GitHub Release"
fi

# ------------------------------------------------------------------------------
# 阶段 4: 调用全局引擎同步 Homebrew Tap
# ------------------------------------------------------------------------------
if [ "$SKIP_TAP" = false ]; then
  if [ ! -x "$SYNC_TAP_SCRIPT" ]; then
    echo "❌ 未找到全局 Homebrew 同步脚本: $SYNC_TAP_SCRIPT" >&2
    exit 1
  fi
  echo "🍺 [4/4] 同步更新 ${TAP_REPO}..."
  bash "$SYNC_TAP_SCRIPT" --config "$CONFIG_FILE" --version "$TAG" --dist "$DIST_DIR" --push
else
  echo "⏭️  [4/4] 已跳过 Homebrew Tap 同步"
fi

echo "=========================================="
echo "🎉 ${APP_DISPLAY_NAME} ${TAG} 发布流程全部完成！"
echo "=========================================="
