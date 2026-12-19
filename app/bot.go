package bot

import (
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"strconv"
	"sync"
	"time"

	telebot "gopkg.in/telebot.v3"
)

type Config struct {
	BotToken            string
	AdminID             string
	ChannelID           string
	DeyeIP              string
	DeyePort            int
	DeyeSN              uint32
	Interval            time.Duration
	IntervalDoubleCheck time.Duration
	CountDoubleCheck    int
	DBName              string
	GMTOffset           int
	Version             string
	BuildVersion        string
	Migrations          fs.FS
}

type Bot struct {
	api        *telebot.Bot
	db         *sql.DB
	cfg        Config
	checker    ConnectionChecker
	repo       StatusRepository
	messages   MessageService
	clock      Clock
	location   *time.Location
	mu         sync.Mutex
	stopTicker chan struct{}
	stopOnce   sync.Once
}

func New(cfg Config) (*Bot, error) {
	if cfg.Interval <= 0 {
		return nil, fmt.Errorf("interval must be positive")
	}
	if cfg.IntervalDoubleCheck <= 0 {
		return nil, fmt.Errorf("interval double check must be positive")
	}
	if cfg.CountDoubleCheck <= 0 {
		return nil, fmt.Errorf("count double check must be positive")
	}
	if cfg.DeyeIP == "" || cfg.DeyePort <= 0 || cfg.DeyeSN == 0 {
		return nil, fmt.Errorf("DEYE_IP, DEYE_PORT and DEYE_SN are required")
	}

	pref := telebot.Settings{
		Token:  cfg.BotToken,
		Poller: &telebot.LongPoller{Timeout: 20 * time.Second},
	}

	api, err := telebot.NewBot(pref)
	if err != nil {
		return nil, fmt.Errorf("create telegram bot: %w", err)
	}

	db, err := OpenDB(cfg.DBName)
	if err != nil {
		return nil, err
	}

	if err := ApplyMigrations(db, cfg.Migrations); err != nil {
		_ = db.Close()
		return nil, err
	}

	location := time.FixedZone("local", cfg.GMTOffset*3600)

	b := &Bot{
		api:        api,
		db:         db,
		cfg:        cfg,
		checker:    newConnectionChecker(cfg),
		repo:       NewSQLiteStatusRepository(db),
		messages:   NewTelebotMessageService(api),
		clock:      realClock{},
		location:   location,
		stopTicker: make(chan struct{}),
	}

	b.registerHandlers()
	return b, nil
}

func (b *Bot) Start() {
	if err := b.messages.Send(b.cfg.AdminID, "Bot connected"); err != nil {
		log.Printf("Failed to send startup message: %v", err)
	}

	b.runStatusCheck()

	go b.loop()
	b.api.Start()
}

func (b *Bot) Stop() {
	b.stopOnce.Do(func() {
		close(b.stopTicker)
		b.api.Stop()
		if b.db != nil {
			if err := b.db.Close(); err != nil {
				log.Printf("Failed to close database: %v", err)
			}
		}
	})
}

func (b *Bot) loop() {
	ticker := time.NewTicker(b.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			b.runStatusCheck()
		case <-b.stopTicker:
			return
		}
	}
}

func (b *Bot) registerHandlers() {
	b.api.Use(b.adminOnly)

	b.api.Handle("/start", b.handleStart)
	b.api.Handle("/status", b.handleStatus)
	b.api.Handle("/clear_status", b.handleClearStatus)
	b.api.Handle("/build_version", b.handleBuildVersion)

	statusButton := (&telebot.ReplyMarkup{}).Data("Status", "status")
	b.api.Handle(&statusButton, b.handleStatusButton)
}

func (b *Bot) adminOnly(next telebot.HandlerFunc) telebot.HandlerFunc {
	return func(c telebot.Context) error {
		if c.Sender() == nil || strconv.FormatInt(c.Sender().ID, 10) != b.cfg.AdminID {
			if c.Sender() != nil {
				log.Printf("Unauthorized access from id=%d username=%s", c.Sender().ID, c.Sender().Username)
			}
			return nil
		}
		if c.Message() != nil {
			log.Printf("Command %s received.", c.Message().Text)
		}
		return next(c)
	}
}

func (b *Bot) handleStart(c telebot.Context) error {
	return c.Send(StartMessage(), StatusMarkup())
}

func (b *Bot) handleStatus(c telebot.Context) error {
	return c.Send(b.buildStatusInfo(), StatusMarkup())
}

func (b *Bot) handleStatusButton(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		log.Printf("Failed to respond to Status button: %v", err)
	}
	return b.handleStatus(c)
}

func (b *Bot) handleClearStatus(c telebot.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	data, err := b.repo.Load()
	if err != nil {
		log.Printf("Failed to load status: %v", err)
		return c.Send("Failed to clear stored status", StatusMarkup())
	}

	data.Status = StatusUndefined
	data.Timestamp = time.Time{}
	if err := b.repo.Save(data); err != nil {
		log.Printf("Failed to clear status: %v", err)
		return c.Send("Failed to clear stored status", StatusMarkup())
	}

	return c.Send("Status data cleared", StatusMarkup())
}

func (b *Bot) handleBuildVersion(c telebot.Context) error {
	version := b.cfg.Version
	if version == "" {
		version = "unknown"
	}
	build := b.cfg.BuildVersion
	if build == "" {
		build = "unknown"
	}
	return c.Send(fmt.Sprintf("Version: %s\nBuild: %s", version, build), StatusMarkup())
}

func (b *Bot) runStatusCheck() {
	b.mu.Lock()
	defer b.mu.Unlock()

	data, err := b.repo.Load()
	if err != nil {
		log.Printf("Failed to load status: %v", err)
		return
	}

	current, diagnostics := b.checker.Check()
	b.sendDeyeDiagnostics(diagnostics)
	if current == StatusUnknown {
		return
	}
	if data.Status != StatusUndefined && data.Status != current {
		if !b.confirmStatusChange(current) {
			return
		}
	}

	now := b.clock.Now()
	outcome := EvaluateStatusCheck(data, current, now)

	if outcome.Persist {
		if err := b.repo.Save(outcome.Data); err != nil {
			log.Printf("Failed to save status: %v", err)
			return
		}
	}

	if outcome.ChannelMessage != "" {
		adminMessage := FormatStatusChangedMessage(current, outcome.PreviousDuration, now, b.location)
		if err := b.messages.Send(b.cfg.AdminID, adminMessage); err != nil {
			log.Printf("Failed to send admin status change message: %v", err)
		}

		if b.cfg.ChannelID == "" {
			log.Println("CHANNEL_ID is not set, skipping channel post")
			return
		}
		if err := b.messages.SendToChannel(b.cfg.ChannelID, outcome.ChannelMessage); err != nil {
			log.Printf("Failed to send channel message: %v", err)
		}
	}
}

func (b *Bot) sendDeyeDiagnostics(diagnostics []string) {
	for _, message := range diagnostics {
		if err := b.messages.Send(b.cfg.AdminID, message); err != nil {
			log.Printf("Failed to send Deye diagnostic to admin: %v", err)
		}
	}
}

func (b *Bot) confirmStatusChange(target Status) bool {
	for check := 1; check < b.cfg.CountDoubleCheck; check++ {
		time.Sleep(b.cfg.IntervalDoubleCheck)
		current, diagnostics := b.checker.Check()
		b.sendDeyeDiagnostics(diagnostics)
		if current != target || current == StatusUnknown {
			return false
		}
	}
	return true
}

func newConnectionChecker(cfg Config) ConnectionChecker {
	return NewDeyeGridChecker(cfg.DeyeIP, cfg.DeyePort, cfg.DeyeSN, defaultDeyeTimeout)
}

func (b *Bot) buildStatusInfo() string {
	status, diagnostics := b.checker.Check()
	b.sendDeyeDiagnostics(diagnostics)
	data, err := b.repo.Load()
	if err != nil {
		log.Printf("Failed to load status for /status: %v", err)
		return FormatStatusInfo(status, StatusData{}, b.clock.Now(), b.location)
	}
	return FormatStatusInfo(status, data, b.clock.Now(), b.location)
}
