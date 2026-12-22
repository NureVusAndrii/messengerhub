package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"messengerhub/internal/messenger"
)

const version = "0.1.0"

// Run processes command-line arguments and returns an exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printHelp(stdout)
		return 0
	}

	switch args[0] {
	case "help", "--help", "-h":
		printHelp(stdout)
		return 0

	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "MessengerHub CLI v%s\n", version)
		return 0

	case "send":
		return runSend(args[1:], stdout, stderr)

	default:
		fmt.Fprintf(stderr, "Error: unknown command %q\n", args[0])
		fmt.Fprintln(stderr, "Run 'messenger --help' for usage.")
		return 2
	}
}

// runSend parses and validates the send command.
func runSend(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("send", flag.ContinueOnError)
	flags.SetOutput(stderr)

	platform := flags.String(
		"to",
		"",
		"Target messaging platform",
	)

	message := flags.String(
		"message",
		"",
		"Message text",
	)

	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage:")
		fmt.Fprintln(
			flags.Output(),
			"  messenger send --to <platform> --message <text>",
		)
		fmt.Fprintln(flags.Output(), "\nOptions:")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}

		return 2
	}

	if flags.NArg() > 0 {
		fmt.Fprintln(stderr, "Error: unexpected positional arguments.")
		return 2
	}

	target := strings.ToLower(strings.TrimSpace(*platform))

	if target == "" {
		fmt.Fprintln(stderr, "Error: target platform is required.")
		return 2
	}

	if !isSupportedPlatform(target) {
		fmt.Fprintf(stderr, "Error: unsupported platform %q\n", target)
		return 2
	}

	if strings.TrimSpace(*message) == "" {
		fmt.Fprintln(stderr, "Error: message cannot be empty.")
		return 2
	}

	switch target {
	case "telegram":
		return sendTelegram(*message, stdout, stderr)

	case "discord", "slack":
		fmt.Fprintf(
			stderr,
			"Error: %s integration is not implemented yet.\n",
			target,
		)
		return 1
	}

	return 2
}

// sendTelegram sends a message using the configured Telegram client.
func sendTelegram(message string, stdout, stderr io.Writer) int {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	chatID := os.Getenv("TELEGRAM_CHAT_ID")

	client, err := messenger.NewTelegramClient(token, chatID)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "Sending message to Telegram...")

	if err := client.Send(message); err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "Message sent successfully.")
	return 0
}

// isSupportedPlatform checks whether a platform is recognized.
func isSupportedPlatform(platform string) bool {
	switch platform {
	case "telegram", "discord", "slack":
		return true
	default:
		return false
	}
}

// printHelp displays the application usage.
func printHelp(w io.Writer) {
	fmt.Fprintf(w, `MessengerHub CLI v%s
One command. Multiple messengers.

Usage:
  messenger <command> [options]

Commands:
  send       Send a message to a messaging platform
  help       Display help information
  version    Display application version

Global options:
  -h, --help       Display help information
  -v, --version    Display application version

Platforms:
  telegram   Available
  discord    Coming soon
  slack      Coming soon

Environment variables:
  TELEGRAM_BOT_TOKEN   Telegram bot API token
  TELEGRAM_CHAT_ID     Telegram destination chat ID

Examples:
  messenger send --to telegram --message "Hello, world!"

Run 'messenger send --help' for command-specific help.
`, version)
}
