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

cat > "$tmp/elogger-tgbot-restart.service" << EOF
[Unit]
Description=Restart elogger-tgbot
After=network.target

[Service]
Type=oneshot
ExecStart=/bin/systemctl restart elogger-tgbot
EOF

cat > "$tmp/elogger-tgbot-restart.timer" << EOF
[Unit]
Description=Restart elogger-tgbot every 2 hours

[Timer]
OnBootSec=2h
OnUnitActiveSec=2h
Persistent=true

[Install]
WantedBy=timers.target
EOF

echo "Copying setup files..."
"${SCP[@]}" ../logrotate.conf \
  "$tmp/elogger-tgbot.service" \
  "$tmp/elogger-tgbot-restart.service" \
  "$tmp/elogger-tgbot-restart.timer" \
  "$PI_USER@$PI_HOST:/tmp/"

echo "Installing logrotate, systemd service, and restart timer..."
"${SSH[@]}" "\
set -euo pipefail
sudo mv /tmp/logrotate.conf /etc/logrotate.d/elogger-tgbot
sudo chown root:root /etc/logrotate.d/elogger-tgbot
sudo mv /tmp/elogger-tgbot.service /etc/systemd/system/
sudo mv /tmp/elogger-tgbot-restart.service /etc/systemd/system/
sudo mv /tmp/elogger-tgbot-restart.timer /etc/systemd/system/
chmod +x '$PI_ROOT_PATH/$PI_BINARY' || true
if systemctl list-unit-files | grep -q '^elogger-tgbot.timer'; then
  sudo systemctl disable --now elogger-tgbot.timer || true
  sudo rm -f /etc/systemd/system/elogger-tgbot.timer
fi
sudo systemctl daemon-reload
sudo systemctl enable elogger-tgbot
sudo systemctl enable --now elogger-tgbot-restart.timer
"

echo "Raspberry Pi setup complete. The bot will auto-start on reboot and restart every 2 hours."
