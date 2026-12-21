#!/bin/zsh

LABEL="com.vincent.sonic-lens.job"
DOMAIN="gui/$(id -u)"
SERVICE="$DOMAIN/$LABEL"
PLIST="$HOME/Library/LaunchAgents/$LABEL.plist"
if [[ ! -f "$PLIST" ]]; then
  echo "未检测到 $PLIST，请先运行 ./shell/script/build_sonic-lens_launchctl.sh 进行初始化配置。"
  exit 1
fi

echo "正在加载并启动 $LABEL ..."
if launchctl print "$SERVICE" >/dev/null 2>&1; then
  launchctl kickstart -k "$SERVICE"
else
  launchctl bootstrap "$DOMAIN" "$PLIST"
fi
sleep 1
echo "已触发启动。检查监听端口 8082:"
lsof -i :8082 || echo "服务正在拉起中，请稍候检查..."
