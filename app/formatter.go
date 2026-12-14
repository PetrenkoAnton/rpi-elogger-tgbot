package bot

import (
	"fmt"
	"time"
)

func FormatDuration(d time.Duration) string {
	seconds := int64(d.Seconds())
	if seconds < 0 {
		return "(невідомо)"
	}

	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	minutes := (seconds % 3600) / 60

	if days > 0 {
		return fmt.Sprintf("%d дн. %d год. %d хв.", days, hours, minutes)
	}
	return fmt.Sprintf("%d год. %d хв.", hours, minutes)
}

func FormatChangeMessage(status Status, duration time.Duration) string {
	durationStr := FormatDuration(duration)
	if status == StatusConnected {
		return "💡 Увімкнення світла.\nСвітла не було " + durationStr
	}
	return "🚫 Відключення світла.\nСвітло було " + durationStr
}

func FormatStatusDuration(d time.Duration) string {
	seconds := int64(d.Seconds())
	if seconds < 0 {
		seconds = 0
	}
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	return fmt.Sprintf("%dh %dmin", hours, minutes)
}

func FormatStatusInfo(status Status, data StatusData, now time.Time, loc *time.Location) string {
	grid := "Unknown"
	switch status {
	case StatusConnected:
		grid = "Connected"
	case StatusDisconnected:
		grid = "Disconnected"
	}
	info := "Grid: " + grid
	if data.Status == StatusUndefined || data.Timestamp.IsZero() {
		return info
	}

	when := data.Timestamp
	if loc != nil {
		when = when.In(loc)
	}
	info += "\nDuration: " + FormatStatusDuration(now.Sub(data.Timestamp))
	info += "\nSince: " + when.Format("15:04:05 02.01.2006")
	return info
}

func FormatStatusChangedMessage(status Status, data StatusData, now time.Time, loc *time.Location) string {
	return "Status changed!\n\n" + FormatStatusInfo(status, data, now, loc)
}

func StartMessage() string {
	return "Available commands:\n\n" +
		"/start - Show this message\n" +
		"/status - Get system status\n" +
		"/clear_status - Clear stored status data\n" +
		"/build_version - Show current build version"
}
