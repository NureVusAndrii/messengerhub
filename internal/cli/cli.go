package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"messengerhub/internal/config"
	"messengerhub/internal/database"
	"messengerhub/internal/destination"
	"messengerhub/internal/formatter"
	"messengerhub/internal/messenger"
	"messengerhub/internal/notification"
	"messengerhub/internal/service"
)

const version = "1.0.0"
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

	case "targets":
		return runTargets(args[1:], stdout, stderr)

	case "history":
		return runHistory(args[1:], stdout, stderr)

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

	targets := flags.String(
		"to",
		"",
		"Target platforms, destinations or groups",
	)

	message := flags.String(
		"message",
		"",
		"Message text",
	)

	noHistory := flags.Bool(
		"no-history",
		false,
		"Do not save the message to local history",
	)

	formatFlag := flags.String("format", "plain", "Message format (plain or markdown)")

	levelFlag := flags.String("level", "", "Notification level (info, success, warning or error)")

	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), `Usage:
  messenger send --to <targets> --message <text> [options]

Options:`)

		flags.PrintDefaults()

		fmt.Fprintln(flags.Output(), `
Examples:
  messenger send --to telegram --message "Hello!"
  messenger send --to "telegram,discord" --message "Hello!"
  messenger send --to all --message "System update"
  messenger send --to developers --message "Build successful"
  messenger send --to "developers,alerts" --message "System update"
  messenger send --to all --message "**Build successful**" --format markdown
  messenger send --to developers --message "Deployment completed" --level success --format markdown
  messenger send --to telegram --message "Private message" --no-history`)
	}

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if flags.NArg() > 0 {
		fmt.Fprintln(stderr, "Error: unexpected positional arguments.")
		return 2
	}

	if strings.TrimSpace(*targets) == "" {
		fmt.Fprintln(stderr, "Error: at least one target is required.")
		return 2
	}

	if strings.TrimSpace(*message) == "" {
		fmt.Fprintln(stderr, "Error: message cannot be empty.")
		return 2
	}

	messageFormat, err := formatter.ParseFormat(*formatFlag)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 2
	}

	level, err := notification.ParseLevel(*levelFlag)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 2
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	defaultFactory := func(platform string) (messenger.Messenger, error) {
		return messenger.NewClient(platform, cfg)
	}

	return sendToTargets(
		*targets,
		level.Apply(*message, messageFormat == formatter.Markdown),
		defaultFactory,
		cfg.Value,
		messageFormat,
		*noHistory,
		stdout,
		stderr,
	)
}

// sendToTargets resolves destinations and performs concurrent delivery.
func sendToTargets(
	expression string,
	message string,
	defaultFactory service.ClientFactory,
	lookup func(string) string,
	messageFormat formatter.Format,
	noHistory bool,
	stdout, stderr io.Writer,
) int {
	registry, err := destination.Load(destination.DefaultConfigPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	targets, err := registry.Resolve(expression)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 2
	}

	names := make([]string, 0, len(targets))
	targetMap := make(map[string]destination.Target, len(targets))

	for _, target := range targets {
		names = append(names, target.Name)
		targetMap[target.Name] = target
	}

	var repository *database.HistoryRepository

	if !noHistory {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			databaseTimeout,
		)

		db, err := database.Open(ctx, database.DefaultPath)
		cancel()

		if err != nil {
			fmt.Fprintf(
				stderr,
				"Error: failed to initialize history database: %v\n",
				err,
			)
			fmt.Fprintln(stderr, "No messages were sent.")
			return 1
		}

		defer db.Close()

		repository = database.NewHistoryRepository(db)
	}

	factory := func(name string) (messenger.Messenger, error) {
		target, exists := targetMap[name]
		if !exists {
			return nil, messenger.NewDeliveryError(
				name,
				messenger.ErrorConfiguration,
				0,
				"destination is not configured",
			)
		}

		var client messenger.Messenger
		var err error
		if target.Builtin {
			client, err = defaultFactory(target.Platform)
		} else {
			client, err = target.Destination.NewClient(lookup)
		}
		if err != nil {
			return nil, err
		}
		return messenger.WithFormat(client, messageFormat)
	}

	messageService := service.NewMessengerService(factory)

	fmt.Fprintf(
		stdout,
		"Sending message to %d destination(s)...\n\n",
		len(names),
	)

	createdAt := time.Now().UTC()

	report, err := messageService.Send(names, message)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	printDeliveryReport(report, stdout, stderr)

	exitCode := 0

	if report.HasFailures() {
		exitCode = 1
	}

	if noHistory {
		fmt.Fprintln(stdout, "\nHistory: disabled for this message.")
		return exitCode
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		databaseTimeout,
	)
	defer cancel()

	messageID, err := saveDeliveryHistory(
		ctx,
		repository,
		message,
		createdAt,
		report,
		targetMap,
	)
	if err != nil {
		fmt.Fprintf(
			stderr,
			"\nError: failed to save delivery history: %v\n",
			err,
		)

		fmt.Fprintln(
			stderr,
			"Delivery attempts have already completed. Do not resend automatically.",
		)

		return 1
	}

	fmt.Fprintf(
		stdout,
		"\nHistory: saved as message #%d\n",
		messageID,
	)

	return exitCode
}

// printDeliveryReport displays the results of message delivery.
func printDeliveryReport(
	report service.DeliveryReport,
	stdout, stderr io.Writer,
) {
	for _, result := range report.Results {
		duration := result.Duration.Round(time.Millisecond)

		if result.IsSuccess() {
			fmt.Fprintf(
				stdout,
				"[SUCCESS] %s: message delivered (%s)\n",
				result.Platform,
				duration,
			)

			continue
		}

		var deliveryError *messenger.DeliveryError

		if errors.As(result.Error, &deliveryError) &&
			deliveryError != nil {
			if deliveryError.StatusCode > 0 {
				fmt.Fprintf(
					stderr,
					"[FAILED]  %s: %s (HTTP %d, %s)\n",
					result.Platform,
					deliveryError.Kind,
					deliveryError.StatusCode,
					duration,
				)
			} else {
				fmt.Fprintf(
					stderr,
					"[FAILED]  %s: %s (%s)\n",
					result.Platform,
					deliveryError.Kind,
					duration,
				)
			}

			fmt.Fprintf(
				stderr,
				"  %s\n",
				deliveryError.Message,
			)

			if deliveryError.RetryAfter > 0 {
				fmt.Fprintf(
					stderr,
					"  Retry after: %s\n",
					deliveryError.RetryAfter,
				)
			}

			continue
		}

		fmt.Fprintf(
			stderr,
			"[FAILED]  %s: unexpected delivery error (%s)\n",
			result.Platform,
			duration,
		)
	}

	fmt.Fprintln(stdout, "\nDelivery summary:")
	fmt.Fprintf(stdout, "  Total:      %d\n", len(report.Results))
	fmt.Fprintf(stdout, "  Successful: %d\n", report.SuccessCount())
	fmt.Fprintf(stdout, "  Failed:     %d\n", report.FailureCount())
	fmt.Fprintf(
		stdout,
		"  Duration:   %s\n",
		report.Duration.Round(time.Millisecond),
	)
}

// printHelp displays the application usage.
func printHelp(w io.Writer) {
	fmt.Fprintf(w, `MessengerHub CLI v%s
One command. Multiple messengers.

Usage:
  messenger <command> [options]

Commands:
  send       Send a message to one or more destinations
  targets    List and inspect messaging destinations
  history    View and manage message delivery history
  help       Display help information
  version    Display application version

Global options:
  -h, --help       Display help information
  -v, --version    Display application version

Supported platforms:
  %s

Target selection:
  Specify a built-in platform, a named destination,
  a group or a comma-separated list of targets.

  Use 'all' to send a message to all built-in platforms.

  Duplicate target names are automatically removed.
  Nested destination groups are supported.

Configuration:
  .env           Credentials and environment settings
  targets.json   Named destinations and groups

  Environment variables take precedence over .env values.

  Copy .env.example to .env and configure your credentials.
  Copy targets.example.json to targets.json to configure
  named destinations and groups.

Environment variables:
  TELEGRAM_BOT_TOKEN   Telegram bot API token
  TELEGRAM_CHAT_ID     Telegram destination chat ID
  DISCORD_WEBHOOK_URL  Discord incoming webhook URL
  SLACK_WEBHOOK_URL    Slack incoming webhook URL

Message formatting:
  Use --format plain (default) or --format markdown.

Notification levels:
  Use --level info, success, warning or error.
  Omit --level to send without a notification prefix.

History:
  Messages and delivery results are stored locally in
  data/messengerhub.db.

  Use --no-history to disable storage for a message.
  The local database is not encrypted.

Examples:
  messenger send --to telegram --message "Hello, world!"
  messenger send --to "telegram,discord" --message "Deployment complete"
  messenger send --to all --message "Build successful"
  messenger send --to telegram-dev --message "Development update"
  messenger send --to developers --message "New version released"
  messenger send --to "developers,alerts" --message "System update"
  messenger send --to all --message "**Build successful**" --format markdown
  messenger send --to developers --message "Deployment completed" --level success --format markdown
  messenger send --to telegram --message "Private message" --no-history

  messenger targets list
  messenger targets show developers

  messenger history
  messenger history --limit 20
  messenger history --platform telegram
  messenger history --status failed
  messenger history show 1
  messenger history delete 1

Run 'messenger send --help' for send command usage.
Run 'messenger targets --help' for destination command usage.
Run 'messenger history --help' for history command usage.
`, version, strings.Join(destination.BuiltinPlatforms(), "\n  "))
}
