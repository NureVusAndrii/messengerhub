package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func releaseEnvFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDotenvSupportedSyntax(t *testing.T) {
	path := releaseEnvFile(t, "\uFEFF# comment\r\n\r\nFIRST = plain\r\nDOUBLE=\"a=b\"\r\nSINGLE='two words'\r\nEMPTY=\r\nFIRST=updated\r\n")
	got, err := loadEnvFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"FIRST":  "updated",
		"DOUBLE": "a=b",
		"SINGLE": "two words",
		"EMPTY":  "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDotenvRejectsMalformedEntries(t *testing.T) {
	for _, text := range []string{
		"MISSING_EQUALS",
		"1BAD=value",
		"BAD-KEY=value",
		"UNTERMINATED=\"value",
	} {
		t.Run(text, func(t *testing.T) {
			if _, err := loadEnvFile(releaseEnvFile(t, text)); err == nil {
				t.Error("expected a configuration parsing error")
			}
		})
	}
}

func TestDotenvMissingFileIsOptional(t *testing.T) {
	got, err := loadEnvFile(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want an empty configuration", got, err)
	}
}

func TestConfigValidationPerPlatform(t *testing.T) {
	cfg := Config{Telegram: TelegramConfig{BotToken: "test_token", ChatID: "42"}}
	if err := cfg.Validate("telegram"); err != nil {
		t.Fatal(err)
	}
	for _, platform := range []string{"discord", "slack", "unknown"} {
		if err := cfg.Validate(platform); err == nil {
			t.Errorf("expected a validation error for %s", platform)
		}
	}
}
