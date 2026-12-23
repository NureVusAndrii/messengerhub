package formatter

import "testing"

func TestParseFormat(t *testing.T) {
	tests := []struct {
		input   string
		want    Format
		wantErr bool
	}{
		{"plain", Plain, false},
		{"markdown", Markdown, false},
		{" MARKDOWN ", Markdown, false},
		{"Plain", Plain, false},
		{"html", "", true},
		{"unknown", "", true},
		{"", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseFormat(tt.input)

			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPlainMessage(t *testing.T) {
	message := "**Hello** <world> & test"

	for _, platform := range []string{
		"telegram",
		"discord",
		"slack",
	} {
		t.Run(platform, func(t *testing.T) {
			result, err := FormatMessage(
				platform,
				message,
				Plain,
			)
			if err != nil {
				t.Fatal(err)
			}

			if result.Text != message {
				t.Errorf(
					"got %q, want %q",
					result.Text,
					message,
				)
			}

			if result.ParseMode != "" {
				t.Error("plain messages must not set parse mode")
			}

			if result.Markdown {
				t.Error("Markdown must be disabled")
			}
		})
	}
}

func TestMarkdownFormatting(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		input    string
		want     string
	}{
		{
			"telegram bold",
			"telegram",
			"**Hello**",
			"<b>Hello</b>",
		},
		{
			"telegram italic",
			"telegram",
			"*Hello*",
			"<i>Hello</i>",
		},
		{
			"telegram strikethrough",
			"telegram",
			"~~Hello~~",
			"<s>Hello</s>",
		},
		{
			"telegram inline code",
			"telegram",
			"`go test`",
			"<code>go test</code>",
		},
		{
			"telegram code block",
			"telegram",
			"```go test\n go build```",
			"<pre>go test\n go build</pre>",
		},
		{
			"telegram HTML escaping",
			"telegram",
			"**A < B & C > D**",
			"<b>A &lt; B &amp; C &gt; D</b>",
		},
		{
			"telegram literal HTML",
			"telegram",
			"<b>Hello</b>",
			"&lt;b&gt;Hello&lt;/b&gt;",
		},
		{
			"discord bold",
			"discord",
			"**Hello**",
			"**Hello**",
		},
		{
			"discord italic",
			"discord",
			"_Hello_",
			"*Hello*",
		},
		{
			"discord strikethrough",
			"discord",
			"~~Hello~~",
			"~~Hello~~",
		},
		{
			"discord inline code",
			"discord",
			"`go test`",
			"`go test`",
		},
		{
			"slack bold",
			"slack",
			"**Hello**",
			"*Hello*",
		},
		{
			"slack italic",
			"slack",
			"*Hello*",
			"_Hello_",
		},
		{
			"slack strikethrough",
			"slack",
			"~~Hello~~",
			"~Hello~",
		},
		{
			"slack escaping",
			"slack",
			"A < B & C > D",
			"A &lt; B &amp; C &gt; D",
		},
		{
			"multiple elements",
			"telegram",
			"**Build** completed in *10 seconds*.",
			"<b>Build</b> completed in <i>10 seconds</i>.",
		},
		{
			"unclosed formatting",
			"telegram",
			"**Hello",
			"**Hello",
		},
		{
			"unicode message",
			"telegram",
			"**Привіт** 🚀",
			"<b>Привіт</b> 🚀",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := FormatMessage(
				tt.platform,
				tt.input,
				Markdown,
			)
			if err != nil {
				t.Fatal(err)
			}

			if result.Text != tt.want {
				t.Errorf(
					"got %q, want %q",
					result.Text,
					tt.want,
				)
			}

			if !result.Markdown {
				t.Error("Markdown must be enabled")
			}
		})
	}
}

func TestTelegramParseMode(t *testing.T) {
	result, err := FormatMessage(
		"telegram",
		"**Hello**",
		Markdown,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.ParseMode != "HTML" {
		t.Errorf(
			"got parse mode %q, want HTML",
			result.ParseMode,
		)
	}
}

func TestInvalidPlatform(t *testing.T) {
	_, err := FormatMessage(
		"unknown",
		"Hello",
		Markdown,
	)

	if err == nil {
		t.Fatal("expected an unsupported platform error")
	}
}

func TestInvalidFormat(t *testing.T) {
	_, err := FormatMessage(
		"telegram",
		"Hello",
		Format("invalid"),
	)

	if err == nil {
		t.Fatal("expected an unsupported format error")
	}
}
