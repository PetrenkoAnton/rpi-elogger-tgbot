package bot

import "time"

type Status string

const (
	StatusUndefined    Status = "undefined"
	StatusDisconnected Status = "disconnected"
	StatusConnected    Status = "connected"
	StatusUnknown      Status = "unknown"
)

func (s Status) Label() string {
	switch s {
	case StatusConnected:
		return "connected"
	case StatusDisconnected:
		return "disconnected"
	case StatusUnknown:
		return "unknown"
	default:
		return "undefined"
	}
}

type StatusData struct {
	Status    Status
	Timestamp time.Time
}

type CheckOutcome struct {
	Data             StatusData
	ChannelMessage   string
	PreviousDuration time.Duration
	Persist          bool
}

type ConnectionChecker interface {
	Check() (Status, []string)
}

type StatusRepository interface {
	Load() (StatusData, error)
	Save(StatusData) error
}

type MessageService interface {
	Send(chatID, text string) error
	SendToChannel(chatID, text string) error
}

type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time {
	return time.Now()
}
