# Raspberry Pi Telegram Bot Electricity Logger

Raspberry Pi Telegram bot for electricity monitoring. The bot reads grid voltage from a Deye/Solarman Wi-Fi logger (`DEYE_IP:DEYE_PORT`, register 150) so a dongle that stays online without mains is not treated as “power on”. Confirmed status changes are posted to an optional Telegram channel.

## Features

- **Periodic status monitoring**: every `INTERVAL` seconds the bot reads Deye grid voltage over Solarman V5 (`DEYE_IP:DEYE_PORT`, serial `DEYE_SN`). Grid is `connected` at 55 V or above, `disconnected` at 45 V or below, and `unknown` in between or on a read error.
- **Change confirmation**: after a detected status change, the bot makes `COUNT_DOUBLE_CHECK` matching readings in total. The initial reading is checked again after `INTERVAL_DOUBLE_CHECK` seconds for each remaining reading. Any mismatch or read error cancels the change.
- **Deye diagnostics**: failed grid reads, retry attempts, and final failures after both attempts are written to the application log. They are not sent to Telegram.
- **Admin commands**:
  - `/start` — available commands
  - `/status` — live grid state, duration, and status start time
  - `/clear_status` — reset stored status
  - `/build_version` — compiled version and build stamp
- **Security**: only the configured `ADMIN_ID` is served; other users are ignored. Telegram command text is not written to the application log. Status changes and operational errors are logged locally.
- **Persistent storage**: SQLite stores last status and timestamp across restarts.
- **Timezone**: timestamps in `/status` use `GMT_OFFSET` (default 3, Kyiv).

## Prerequisites

- Go 1.24.0+
- Telegram Bot Token from [@BotFather](https://t.me/BotFather)
- Admin Telegram user ID
- Network access to `DEYE_IP:DEYE_PORT` (Deye WiFi logger, typically TCP 8899) and the logger serial number (`DEYE_SN`)

## Setup

```bash
cp .env.example .env
```

```bash
BOT_TOKEN=
ADMIN_ID=
CHANNEL_ID=
DEYE_IP=192.168.1.100
DEYE_PORT=8899
DEYE_SN=
INTERVAL=30
INTERVAL_DOUBLE_CHECK=10
COUNT_DOUBLE_CHECK=3
GMT_OFFSET=3
DB_NAME="elogger-tgbot.db"
```

## Usage

```bash
go build -o _bin/elogger .
./_bin/elogger
```

Or:

```bash
./build_and_run.sh
```

On start the bot sends `Bot connected` to the admin, then runs an initial status check and starts the periodic ticker. The initial status is stored, but no status-change notification is sent.

Confirmed status changes are posted to `CHANNEL_ID` when it is set. Channel posts contain no inline buttons. Unknown readings do not replace the last known connected/disconnected status.

Admin status-change notifications include the previous state's duration:

```text
Status changed!

Grid: Connected
Duration: 0h 44min
Since: 10:16:20 13.12.2026
```

The `/status` response and admin commands use the `Status` inline button:

```text
Grid: Disconnected
Duration: 0h 44min
Since: 10:16:20 13.12.2026
```

## Raspberry Pi Deployment

Update Raspberry Pi connection details in `.env` / `.prod.env`:

```bash
PI_HOST=
PI_USER=
PI_KEY=
PI_ROOT_PATH=
PI_LOG_FILE="elogger-tgbot.log"
PI_BINARY="elogger-tgbot-rpi"
```

1. Build for ARM64: `./_rpi_scripts/build_for_rpi.sh`
2. Copy binary and env separately if needed: `./_rpi_scripts/copy_bin_to_rpi.sh`
3. Install binary, env, logrotate and systemd: `./_rpi_scripts/setup_rpi.sh`
4. Start / stop / logs: `start_bot_on_rpi.sh`, `stop_bot_on_rpi.sh`, `view_logs_rpi.sh`
5. Database copy: `copy_db_to_rpi.sh`, `copy_db_from_rpi.sh`

`setup_rpi.sh` installs `elogger-tgbot.service` and enables auto-start on reboot.

## Project Structure

```
rpi-tgbot-elogger/
├── main.go                 # Env loading, DI, graceful shutdown
├── app/
│   ├── bot.go              # Telegram handlers and ticker
│   ├── machine.go          # Status confirmation state machine
│   ├── deye.go             # Deye Solarman V5 grid-voltage checker and diagnostics
│   ├── repository.go       # SQLite status storage
│   ├── formatter.go        # Admin/channel message text
│   └── messages.go         # Telegram sender
├── migrations/001_initial.sql
├── _rpi_scripts/           # Raspberry Pi deploy helpers
├── build_and_run.sh
├── .env.example
├── VERSION
└── VERSION_BUILD
```
