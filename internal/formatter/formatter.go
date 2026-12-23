package formatter

import (
	"fmt"
	"html"
	"strings"
)

// Format represents the message formatting mode.
type Format string

const (
	Plain    Format = "plain"
	Markdown Format = "markdown"
)

// ParseFormat validates and normalizes a formatting mode.
func ParseFormat(value string) (Format, error) {
	format := Format(strings.ToLower(strings.TrimSpace(value)))

	switch format {
	case Plain, Markdown:
		return format, nil
	default:
		return "", fmt.Errorf("unsupported message format %q", value)
	}
}

// FormattedMessage contains platform-specific message content.
type FormattedMessage struct {
	Text      string
	ParseMode string
	Markdown  bool
}

type delimiter struct {
	value string
	kind  string
}

var delimiters = []delimiter{
	{"```", "codeblock"},
	{"`", "code"},
	{"**", "bold"},
	{"~~", "strike"},
	{"*", "italic"},
	{"_", "italic"},
}

// FormatMessage converts a message into platform-specific content.
func FormatMessage(
	platform string,
	message string,
	format Format,
) (FormattedMessage, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))

	switch platform {
	case "telegram", "discord", "slack":
	default:
		return FormattedMessage{}, fmt.Errorf(
			"unsupported platform %q",
			platform,
		)
	}

	switch format {
	case Plain:
		return FormattedMessage{
			Text: message,
		}, nil

	case Markdown:
		result := FormattedMessage{
			Text:     renderMarkdown(platform, message),
			Markdown: true,
		}

		if platform == "telegram" {
			result.ParseMode = "HTML"
		}

		return result, nil

	default:
		return FormattedMessage{}, fmt.Errorf(
			"unsupported message format %q",
			format,
		)
	}
}

// renderMarkdown converts supported Markdown elements.
func renderMarkdown(platform, message string) string {
	var result strings.Builder

	for len(message) > 0 {
		matched := false

		for _, marker := range delimiters {
			if !strings.HasPrefix(message, marker.value) {
				continue
			}

			remaining := message[len(marker.value):]
			end := strings.Index(remaining, marker.value)

			if end <= 0 {
				continue
			}

			content := remaining[:end]

			if marker.kind != "codeblock" &&
				strings.Contains(content, "\n") {
				continue
			}

			result.WriteString(
				renderElement(platform, marker.kind, content),
			)

			message = remaining[end+len(marker.value):]
			matched = true

			break
		}

		if matched {
			continue
		}

		// Preserve unmatched formatting markers as literal text.
		literal := message[:1]

		for _, marker := range delimiters {
			if strings.HasPrefix(message, marker.value) {
				literal = marker.value
				break
			}
		}

		result.WriteString(escapeText(platform, literal))
		message = message[len(literal):]
	}

	return result.String()
}

// renderElement renders a supported formatting element.
func renderElement(platform, kind, content string) string {
	switch platform {
	case "telegram":
		content = html.EscapeString(content)

		switch kind {
		case "bold":
			return "<b>" + content + "</b>"
		case "italic":
			return "<i>" + content + "</i>"
		case "strike":
			return "<s>" + content + "</s>"
		case "code":
			return "<code>" + content + "</code>"
		case "codeblock":
			return "<pre>" + content + "</pre>"
		}

	case "discord":
		if kind != "code" && kind != "codeblock" {
			content = escapeText(platform, content)
		}

		switch kind {
		case "bold":
			return "**" + content + "**"
		case "italic":
			return "*" + content + "*"
		case "strike":
			return "~~" + content + "~~"
		case "code":
			return "`" + content + "`"
		case "codeblock":
			return "```" + content + "```"
		}

	case "slack":
		content = escapeText(platform, content)

		switch kind {
		case "bold":
			return "*" + content + "*"
		case "italic":
			return "_" + content + "_"
		case "strike":
			return "~" + content + "~"
		case "code":
			return "`" + content + "`"
		case "codeblock":
			return "```" + content + "```"
		}
	}

	return content
}

// escapeText escapes platform-specific control characters.
func escapeText(platform, text string) string {
	switch platform {
	case "telegram":
		return html.EscapeString(text)

	case "slack":
		replacer := strings.NewReplacer(
			"&", "&amp;",
			"<", "&lt;",
			">", "&gt;",
		)

		return replacer.Replace(text)

	case "discord":
		replacer := strings.NewReplacer(
			"\\", "\\\\",
			"*", "\\*",
			"_", "\\_",
			"~", "\\~",
			"`", "\\`",
			"|", "\\|",
			">", "\\>",
			"#", "\\#",
			"[", "\\[",
			"]", "\\]",
		)

		return replacer.Replace(text)

	default:
		return text
	}
}
