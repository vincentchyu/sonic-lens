#!/bin/zsh

LABEL="com.vincent.sonic-lens.job"
DOMAIN="gui/$(id -u)"
SERVICE="$DOMAIN/$LABEL"
PLIST="$HOME/Library/LaunchAgents/$LABEL.plist"

echo "正在停止 $LABEL ..."
launchctl bootout "$SERVICE" 2>/dev/null || true

if [[ "$1" == "--uninstall" ]]; then
  echo "正在清理 launchd 配置与本地二进制..."
  rm -f "$PLIST"
  rm -f ./shell/bin/sonic-lens
  rm -f ./shell/bin/sonic-applemusic-helper
  rm -f ./shell/bin/sonic-audirvana-helper
fi

echo "服务已停止。"
