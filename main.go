package main

import (
	"embed"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	bot "miltech-tgbot/app"

	"github.com/joho/godotenv"
)

var version string
var buildVersion string

//go:embed migrations/*.sql
var migrationsFS embed.FS

func main() {
	log.SetFlags(log.Ldate | log.Ltime)

	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables")
	}

	botToken := requiredEnv("BOT_TOKEN")
	adminID := requiredEnv("ADMIN_ID")
	deyeIP := requiredEnv("DEYE_IP")
	deyePort, err := parsePort(requiredEnv("DEYE_PORT"))
	if err != nil {
		log.Fatalf("Invalid DEYE_PORT value: %v", err)
	}
	deyeSN, err := parseUint32(requiredEnv("DEYE_SN"))
	if err != nil {
		log.Fatalf("Invalid DEYE_SN value: %v", err)
	}
	if deyeSN == 0 {
		log.Fatal("DEYE_SN must be the Wi-Fi logger serial number, not 0")
	}
	dbName := requiredEnv("DB_NAME")

	interval, err := parseInterval(requiredEnv("INTERVAL"))
	if err != nil {
		log.Fatalf("Invalid INTERVAL value: %v", err)
	}
	intervalDoubleCheck, err := parseInterval(requiredEnv("INTERVAL_DOUBLE_CHECK"))
	if err != nil {
		log.Fatalf("Invalid INTERVAL_DOUBLE_CHECK value: %v", err)
	}
	countDoubleCheck, err := parsePositiveInt(requiredEnv("COUNT_DOUBLE_CHECK"))
	if err != nil {
		log.Fatalf("Invalid COUNT_DOUBLE_CHECK value: %v", err)
	}

	channelID := os.Getenv("CHANNEL_ID")
	if channelID == "" {
		log.Println("CHANNEL_ID is not set, confirmed status changes will not be posted to a channel")
	}

	gmtOffset := 3
	if raw := os.Getenv("GMT_OFFSET"); raw != "" {
		gmtOffset, err = strconv.Atoi(raw)
		if err != nil {
			log.Fatalf("Invalid GMT_OFFSET value: %v", err)
		}
	}

	migrations, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		log.Fatalf("Failed to load migrations: %v", err)
	}

	logVersion := buildVersion
	if logVersion == "" {
		logVersion = "unknown"
	}
	log.Printf("Initializing electricity logger bot (build: %s) →", logVersion)

	telegramBot, err := bot.New(bot.Config{
		BotToken:            botToken,
		AdminID:             adminID,
		ChannelID:           channelID,
		DeyeIP:              deyeIP,
		DeyePort:            deyePort,
		DeyeSN:              deyeSN,
		Interval:            interval,
		IntervalDoubleCheck: intervalDoubleCheck,
		CountDoubleCheck:    countDoubleCheck,
		DBName:              dbName,
		GMTOffset:           gmtOffset,
		Version:             version,
		BuildVersion:        buildVersion,
		Migrations:          migrations,
	})
	if err != nil {
		log.Fatalf("Failed to initialize bot: %v", err)
	}

	go func() {
		log.Println("Starting Telegram bot →")
		telegramBot.Start()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down bot →")
	telegramBot.Stop()
}

func requiredEnv(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s environment variable is not set", key)
	}
	return value
}

func parseInterval(raw string) (time.Duration, error) {
	seconds, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	if seconds <= 0 {
		return 0, strconv.ErrRange
	}
	return time.Duration(seconds) * time.Second, nil
}

func parsePositiveInt(raw string) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	if value <= 0 {
		return 0, strconv.ErrRange
	}
	return value, nil
}

func parsePort(raw string) (int, error) {
	port, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	if port <= 0 || port > 65535 {
		return 0, strconv.ErrRange
	}
	return port, nil
}

func parseUint32(raw string) (uint32, error) {
	value, err := strconv.ParseUint(raw, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(value), nil
}
