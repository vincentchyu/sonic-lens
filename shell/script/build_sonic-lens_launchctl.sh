#!/bin/zsh
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
cd "$PROJECT_ROOT"

GO_ONLY=0
if [[ "$1" == "--go-only" ]]; then
  GO_ONLY=1
fi

echo "==> 工作目录: $PROJECT_ROOT"

# 1. 检查 media-control 依赖（全量初始化时执行）
if [[ "$GO_ONLY" -eq 0 ]]; then
  if ! command -v media-control &> /dev/null; then
    echo "media-control 未安装，正在使用 Homebrew 安装..."
    if ! command -v brew &> /dev/null; then
      echo "错误：未找到 Homebrew，请先安装 Homebrew。"
      exit 1
    fi
    brew install media-control
  else
    echo "media-control 已安装"
  fi
fi

# 2. 定位 Go 编译器（优先 asdf 活跃版本）
GO_BIN=""
if [[ -x "$HOME/.asdf/installs/golang/1.27.1/go/bin/go" ]]; then
  GO_BIN="$HOME/.asdf/installs/golang/1.27.1/go/bin/go"
elif command -v asdf &> /dev/null && asdf which go &> /dev/null; then
  GO_BIN="$(asdf which go)"
else
  GO_BIN="$(command -v go 2>/dev/null || true)"
fi

if [[ -z "$GO_BIN" || ! -x "$GO_BIN" ]]; then
  echo "错误：未找到可执行的 go 编译器"
  exit 1
fi

echo "==> 使用 Go 编译器: $GO_BIN ($("$GO_BIN" version))"

# 3. 原子编译 Go 二进制到 ./shell/bin/（先写临时文件再 mv 替换，避免影响正在运行的旧进程）
mkdir -p ./shell/bin
mkdir -p ./.logs
TMP_BIN="./shell/bin/sonic-lens.tmp"
rm -f "$TMP_BIN"
echo "==> 正在编译 sonic-lens..."
"$GO_BIN" build -o "$TMP_BIN" .
chmod +x "$TMP_BIN"
mv -f "$TMP_BIN" ./shell/bin/sonic-lens
echo "==> 编译完成（已原子替换）: ./shell/bin/sonic-lens"

if [[ "$GO_ONLY" -eq 1 ]]; then
  exit 0
fi

# 3.1 编译 Apple Music & Audirvana 原生事件采集 Helper（未安装 swiftc 时自动跳过并运行时降级）
if command -v swiftc &> /dev/null; then
  echo "==> 正在编译 Apple Music 原生事件采集 Helper..."
  swiftc -O -framework Foundation -framework AppKit -framework ScriptingBridge ./tools/sonic-applemusic-helper/main.swift -o ./shell/bin/sonic-applemusic-helper
  chmod +x ./shell/bin/sonic-applemusic-helper
  echo "==> 编译完成: ./shell/bin/sonic-applemusic-helper"

  echo "==> 正在编译 Audirvana 原生采集 Helper..."
  swiftc -O -framework Foundation -framework AppKit ./tools/sonic-audirvana-helper/main.swift -o ./shell/bin/sonic-audirvana-helper
  chmod +x ./shell/bin/sonic-audirvana-helper
  echo "==> 编译完成: ./shell/bin/sonic-audirvana-helper"
else
  echo "提示：未检测到 swiftc，跳过 Swift Helper 编译（将自动降级使用 AppleScript 采集）"
fi

# 4. 同步 LaunchAgent 配置文件（动态替换路径占位符）
LAUNCH_AGENTS_DIR="$HOME/Library/LaunchAgents"
if [[ ! -d "$LAUNCH_AGENTS_DIR" ]]; then
  echo "==> 创建 LaunchAgents 目录: $LAUNCH_AGENTS_DIR"
  mkdir -p "$LAUNCH_AGENTS_DIR"
fi
TARGET_PLIST="$LAUNCH_AGENTS_DIR/com.vincent.sonic-lens.job.plist"
SOURCE_PLIST="./shell/launch/com.vincent.sonic-lens.job.plist"
TMP_PLIST="$(mktemp /tmp/com.vincent.sonic-lens.job.plist.XXXXXX)"

echo "==> 渲染 plist 模板并同步到 $TARGET_PLIST"
sed "s|__PROJECT_ROOT__|$PROJECT_ROOT|g" "$SOURCE_PLIST" > "$TMP_PLIST"

if ! cp -f "$TMP_PLIST" "$TARGET_PLIST" 2>/dev/null; then
  echo "提示：由于历史文件权限原因需要 sudo 覆盖一次并修正所有者归还给当前用户..."
  sudo cp -f "$TMP_PLIST" "$TARGET_PLIST"
  sudo chown $(id -un):$(id -gn) "$TARGET_PLIST"
fi
rm -f "$TMP_PLIST"
chmod 644 "$TARGET_PLIST"

# 5. 重启 launchctl 守护服务
echo "==> 重新加载 launchctl 服务..."
DOMAIN="gui/$(id -u)"
SERVICE="$DOMAIN/com.vincent.sonic-lens.job"
if launchctl print "$SERVICE" >/dev/null 2>&1; then
  launchctl kickstart -k "$SERVICE"
else
  launchctl bootstrap "$DOMAIN" "$TARGET_PLIST"
fi

echo "==> 部署完成！检查服务状态:"
sleep 1
launchctl print "$SERVICE" 2>/dev/null | grep -E "state =|pid =|last exit code =" || echo "提示：服务已托管至 launchd"
