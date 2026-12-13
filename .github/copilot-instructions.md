# Copilot Instructions for Electricity Logger Telegram Bot

## AI Assistant Guidelines
- **DONT AUTO COMMIT** - Always wait for explicit user instruction before committing changes
- **WRITE SHORT COMMIT MESSAGE** - Keep commit messages concise and relevant when asked to commit and push
- **CP SHORTCUT** - "CP" is recognized as shortcut for "Commit and push current changes"
- **IGNORE SENSITIVE DATA IN .env FILE** - Never view, modify, or reference sensitive data like BOT_TOKEN, ADMIN_ID, or other credentials in the .env file

## Architecture Overview
Go-based Telegram bot with SQLite persistence that monitors electricity by reading Deye grid voltage over Solarman V5 (`DEYE_IP:DEYE_PORT`, `DEYE_SN`). Ported from the ESP32/ESP8266 elogger. Status changes are posted immediately. Built with interface-based services and dependency injection.

## Key Components
- **main.go**: Environment loading, config, bot initialization, graceful shutdown
- **app/bot.go**: Telegram handlers, admin middleware, periodic ticker
- **app/machine.go**: Status evaluation (`EvaluateStatusCheck`)
- **app/deye.go**: Solarman V5 Modbus read of grid voltage (register 150)
- **app/repository.go**: SQLite status storage (replaces EEPROM)
- **app/formatter.go**: Ukrainian status messages matching the ESP bot
- **migrations/001_initial.sql**: Single-row `status_data` table
- **build_and_run.sh**: Builds to `_bin/elogger` and runs locally

## Critical Workflows
- **Build & Run**: `go build -o ./_bin/elogger . && ./_bin/elogger` or `./build_and_run.sh`
- **Database**: Auto-migrates on startup from `migrations/*.sql`
- **Monitoring**: Ticker reads Deye grid voltage every `INTERVAL` seconds
- **Status changes**: Persist and post to the channel immediately; no pending confirmation step

## Project Conventions
- **Admin Auth**: Middleware checks `ADMIN_ID`; unauthorized users are ignored
- **Status Storage**: Repository stores status and unix timestamp
- **Error Handling**: Logs errors and continues; admin commands report failures
- **Configuration**: All settings via environment variables; `.env` loaded with `godotenv`
- **INTERVAL**: Seconds, same as the ESP firmware (`INTERVAL=30`)

## Integration Patterns
- **Telegram API**: `telebot.v3` long poller; handlers in `registerHandlers()`
- **Database**: SQLite via `modernc.org/sqlite`
- **Deye check**: Solarman V5 TCP to `DEYE_IP:DEYE_PORT` (default 8899); grid is on at >=55 V, off at <=45 V, and unknown between thresholds. Requires `DEYE_SN` (logger serial, not inverter). State changes require `COUNT_DOUBLE_CHECK` matching readings separated by `INTERVAL_DOUBLE_CHECK` seconds.
- **Dependency Injection**: Checker, repository, message service, and clock are interfaces

## Commands
- `/start`, `/status`, `/clear_status`, `/build_version`
