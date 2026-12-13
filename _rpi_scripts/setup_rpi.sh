#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")"
source ../.prod.env

: "${PI_KEY:?PI_KEY is not set}"
: "${PI_USER:?PI_USER is not set}"
: "${PI_HOST:?PI_HOST is not set}"
: "${PI_ROOT_PATH:?PI_ROOT_PATH is not set}"
: "${PI_BINARY:?PI_BINARY is not set}"
: "${PI_LOG_FILE:?PI_LOG_FILE is not set}"

local_binary="../_bin/$PI_BINARY"
if [[ ! -f "$local_binary" ]]; then
  echo "Binary not found: $local_binary"
  echo "Run ./build_for_rpi.sh first."
  exit 1
fi

SSH=(ssh -i "$PI_KEY" -q -T "$PI_USER@$PI_HOST")
SCP=(scp -i "$PI_KEY")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Setting up Raspberry Pi for elogger-tgbot..."

cat > "$tmp/elogger-tgbot.service" << EOF
[Unit]
Description=Electricity Logger Telegram Bot
After=network.target

[Service]
Type=simple
User=$PI_USER
WorkingDirectory=$PI_ROOT_PATH
ExecStartPre=/bin/sleep 10
ExecStart=$PI_ROOT_PATH/$PI_BINARY
StandardOutput=append:$PI_ROOT_PATH/$PI_LOG_FILE
StandardError=append:$PI_ROOT_PATH/$PI_LOG_FILE
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

echo "Copying setup files..."
"${SCP[@]}" ../logrotate.conf \
  "$tmp/elogger-tgbot.service" \
  "$local_binary" \
  ../.prod.env \
  "$PI_USER@$PI_HOST:/tmp/"

echo "Installing logrotate and systemd service..."
"${SSH[@]}" "\
set -euo pipefail
sudo mv /tmp/logrotate.conf /etc/logrotate.d/elogger-tgbot
sudo chown root:root /etc/logrotate.d/elogger-tgbot
sudo mv /tmp/elogger-tgbot.service /etc/systemd/system/
sudo mkdir -p '$PI_ROOT_PATH'
sudo mv '/tmp/$PI_BINARY' '$PI_ROOT_PATH/$PI_BINARY'
sudo mv /tmp/.prod.env '$PI_ROOT_PATH/.env'
chmod +x '$PI_ROOT_PATH/$PI_BINARY'
sudo systemctl disable --now elogger-tgbot-restart.timer || true
sudo rm -f /etc/systemd/system/elogger-tgbot-restart.timer
sudo rm -f /etc/systemd/system/elogger-tgbot-restart.service
if systemctl list-unit-files | grep -q '^elogger-tgbot.timer'; then
  sudo systemctl disable --now elogger-tgbot.timer || true
  sudo rm -f /etc/systemd/system/elogger-tgbot.timer
fi
sudo systemctl daemon-reload
sudo systemctl enable --now elogger-tgbot
"

echo "Raspberry Pi setup complete. The bot will auto-start on reboot."
