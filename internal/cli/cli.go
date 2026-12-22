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

	target := flags.String(
		"to",
		"",
		"Target platforms (comma-separated or 'all')",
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
			"  messenger send --to <platforms> --message <text>",
		)

		fmt.Fprintln(flags.Output(), "\nOptions:")
		flags.PrintDefaults()

		fmt.Fprintln(flags.Output(), "\nExamples:")
		fmt.Fprintln(
			flags.Output(),
			`  messenger send --to telegram --message "Hello!"`,
		)
		fmt.Fprintln(
			flags.Output(),
			`  messenger send --to telegram,discord --message "Hello!"`,
		)
		fmt.Fprintln(
			flags.Output(),
			`  messenger send --to all --message "Hello!"`,
		)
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

	platforms, err := messenger.ParsePlatforms(*target)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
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

	return sendMessage(platforms, *message, cfg, stdout, stderr)
}

// sendMessage delivers a message to the selected platforms.
func sendMessage(
	platforms []string,
	message string,
	cfg config.Config,
	stdout, stderr io.Writer,
) int {
	createClient := func(platform string) (messenger.Messenger, error) {
		return messenger.NewClient(platform, cfg)
	}

	messageService := service.NewMessengerService(createClient)

	fmt.Fprintf(
		stdout,
		"Sending message to %d platform(s)...\n\n",
		len(platforms),
	)

	report, err := messageService.Send(platforms, message)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	printDeliveryReport(report, stdout, stderr)

	if report.HasFailures() {
		return 1
	}

	return 0
}

// printDeliveryReport displays the results of message delivery.
func printDeliveryReport(
	report service.DeliveryReport,
	stdout, stderr io.Writer,
) {
	for _, result := range report.Results {
		if result.IsSuccess() {
			fmt.Fprintf(
				stdout,
				"[SUCCESS] %s: message delivered\n",
				result.Platform,
			)
		} else {
			fmt.Fprintf(
				stderr,
				"[FAILED]  %s: %v\n",
				result.Platform,
				result.Error,
			)
		}
	}

	fmt.Fprintln(stdout, "\nDelivery summary:")
	fmt.Fprintf(stdout, "  Total:      %d\n", len(report.Results))
	fmt.Fprintf(stdout, "  Successful: %d\n", report.SuccessCount())
	fmt.Fprintf(stdout, "  Failed:     %d\n", report.FailureCount())
}

// printHelp displays the application usage.
func printHelp(w io.Writer) {
	fmt.Fprintf(w, `MessengerHub CLI v%s
One command. Multiple messengers.

Usage:
  messenger <command> [options]

Commands:
  send       Send a message to one or more messaging platforms
  help       Display help information
  version    Display application version

Global options:
  -h, --help       Display help information
  -v, --version    Display application version

Supported platforms:
  %s

Target selection:
  Specify a single platform, a comma-separated list of platforms,
  or 'all' to send a message to every supported platform.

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
  messenger send --to telegram,discord --message "Deployment complete"
  messenger send --to all --message "Build successful"

Run 'messenger send --help' for command-specific help.
`, version, strings.Join(messenger.SupportedPlatforms(), "\n  "))
}
