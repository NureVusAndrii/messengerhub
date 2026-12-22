package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"messengerhub/internal/config"
	"messengerhub/internal/messenger"
	"messengerhub/internal/service"
)

const version = "0.1.0"
const configPath = ".env"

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

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	return sendMessage(target, *message, cfg, stdout, stderr)
}

// sendMessage creates a messenger client and delivers the message.
func sendMessage(
	platform string,
	message string,
	cfg config.Config,
	stdout, stderr io.Writer,
) int {
	client, err := messenger.NewClient(platform, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	messageService := service.NewMessengerService(client)

	fmt.Fprintf(stdout, "Sending message to %s...\n", platform)

	if err := messageService.Send(message); err != nil {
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

Supported platforms:
  telegram
  discord
  slack

Configuration:
  Settings are loaded from a local .env file and environment
  variables. Environment variables take precedence.

  Copy .env.example to .env and configure your credentials.

Environment variables:
  TELEGRAM_BOT_TOKEN   Telegram bot API token
  TELEGRAM_CHAT_ID     Telegram destination chat ID
  DISCORD_WEBHOOK_URL  Discord incoming webhook URL
  SLACK_WEBHOOK_URL    Slack incoming webhook URL

Examples:
  messenger send --to telegram --message "Hello, world!"
  messenger send --to discord --message "Deployment complete"
  messenger send --to slack --message "Build successful"

Run 'messenger send --help' for command-specific help.
`, version)
}
