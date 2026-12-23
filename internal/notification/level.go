package notification

import (
	"fmt"
	"strings"
)

// Level represents the importance of a notification.
type Level string

const (
	None    Level = ""
	Info    Level = "info"
	Success Level = "success"
	Warning Level = "warning"
	Error   Level = "error"
)

// ParseLevel validates and normalizes a notification level.
func ParseLevel(value string) (Level, error) {
	level := Level(strings.ToLower(strings.TrimSpace(value)))
	switch level {
	case None, Info, Success, Warning, Error:
		return level, nil
	default:
		return None, fmt.Errorf("unsupported notification level %q", value)
	}
}

// Apply adds a notification prefix without changing the original message body.
func (l Level) Apply(message string, markdown bool) string {
	var prefix string
	switch l {
	case Info:
		prefix = "ℹ️ [INFO]"
	case Success:
		prefix = "✅ [SUCCESS]"
	case Warning:
		prefix = "⚠️ [WARNING]"
	case Error:
		prefix = "❌ [ERROR]"
	default:
		return message
	}
	if markdown {
		prefix = "**" + prefix + "**"
	}
	return prefix + "\n\n" + message
}
