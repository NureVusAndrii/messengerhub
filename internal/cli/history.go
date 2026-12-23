package cli

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"messengerhub/internal/database"
	"messengerhub/internal/destination"
	"messengerhub/internal/messenger"
	"messengerhub/internal/service"
)

const defaultHistoryLimit = 10
const maxHistoryLimit = 1000
const databaseTimeout = 10 * time.Second

// runHistory handles message history commands.
func runHistory(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "help", "--help", "-h":
			printHistoryHelp(stdout)
			return 0

		case "show":
			return runHistoryShow(args[1:], stdout, stderr)

		case "delete":
			return runHistoryDelete(args[1:], stdout, stderr)

		case "list":
			return runHistoryList(args[1:], stdout, stderr)
		}
	}

	return runHistoryList(args, stdout, stderr)
}

// runHistoryList parses filters and displays recent messages.
func runHistoryList(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("history", flag.ContinueOnError)
	flags.SetOutput(stderr)

	limit := flags.Int(
		"limit",
		defaultHistoryLimit,
		"Maximum number of messages",
	)

	platform := flags.String(
		"platform",
		"",
		"Filter by messaging platform",
	)

	target := flags.String(
		"destination",
		"",
		"Filter by destination name",
	)

	status := flags.String(
		"status",
		"",
		"Filter by delivery status (success or failed)",
	)

	flags.Usage = func() {
		printHistoryHelp(flags.Output())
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

	if *limit < 1 || *limit > maxHistoryLimit {
		fmt.Fprintf(
			stderr,
			"Error: history limit must be between 1 and %d.\n",
			maxHistoryLimit,
		)
		return 2
	}

	platformName := strings.ToLower(strings.TrimSpace(*platform))
	destinationName := strings.ToLower(strings.TrimSpace(*target))
	statusName := strings.ToLower(strings.TrimSpace(*status))

	if platformName != "" &&
		!destination.IsBuiltinPlatform(platformName) {
		fmt.Fprintf(
			stderr,
			"Error: unsupported platform %q.\n",
			platformName,
		)
		return 2
	}

	if statusName != "" &&
		statusName != string(database.StatusSuccess) &&
		statusName != string(database.StatusFailed) {
		fmt.Fprintln(stderr, "Error: status must be 'success' or 'failed'.")
		return 2
	}

	filter := database.HistoryFilter{
		Limit:       *limit,
		Platform:    platformName,
		Destination: destinationName,
		Status:      database.DeliveryStatus(statusName),
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		databaseTimeout,
	)
	defer cancel()

	db, err := database.Open(ctx, database.DefaultPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer db.Close()

	repository := database.NewHistoryRepository(db)

	entries, err := repository.ListFiltered(ctx, filter)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	printHistoryList(entries, stdout)

	return 0
}

// runHistoryShow displays a complete history entry.
func runHistoryShow(args []string, stdout, stderr io.Writer) int {
	id, err := parseHistoryID(args)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		fmt.Fprintln(stderr, "Usage: messenger history show <id>")
		return 2
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		databaseTimeout,
	)
	defer cancel()

	db, err := database.Open(ctx, database.DefaultPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer db.Close()

	repository := database.NewHistoryRepository(db)

	entry, err := repository.Get(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		fmt.Fprintf(stderr, "Error: message #%d was not found.\n", id)
		return 1
	}

	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	printHistoryEntry(entry, stdout)

	return 0
}

// runHistoryDelete removes a message and its delivery records.
func runHistoryDelete(args []string, stdout, stderr io.Writer) int {
	id, err := parseHistoryID(args)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		fmt.Fprintln(stderr, "Usage: messenger history delete <id>")
		return 2
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		databaseTimeout,
	)
	defer cancel()

	db, err := database.Open(ctx, database.DefaultPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	defer db.Close()

	repository := database.NewHistoryRepository(db)

	err = repository.Delete(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		fmt.Fprintf(stderr, "Error: message #%d was not found.\n", id)
		return 1
	}

	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	fmt.Fprintf(
		stdout,
		"History entry #%d deleted successfully.\n",
		id,
	)

	return 0
}

// parseHistoryID validates a history entry identifier.
func parseHistoryID(args []string) (int64, error) {
	if len(args) != 1 {
		return 0, fmt.Errorf("exactly one message ID is required")
	}

	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("message ID must be a positive integer")
	}

	return id, nil
}

// printHistoryList displays a compact list of stored messages.
func printHistoryList(entries []database.HistoryEntry, w io.Writer) {
	if len(entries) == 0 {
		fmt.Fprintln(w, "No history entries found.")
		return
	}

	fmt.Fprintf(w, "Message history (%d entries)\n\n", len(entries))

	for _, entry := range entries {
		successful := 0

		for _, delivery := range entry.Deliveries {
			if delivery.Status == database.StatusSuccess {
				successful++
			}
		}

		failed := len(entry.Deliveries) - successful

		fmt.Fprintf(
			w,
			"#%d | %s\n",
			entry.Message.ID,
			entry.Message.CreatedAt.Local().Format(
				"2006-01-02 15:04:05 MST",
			),
		)

		fmt.Fprintf(
			w,
			"  Message: %q\n",
			messagePreview(entry.Message.Content, 80),
		)

		fmt.Fprintf(
			w,
			"  Deliveries: %d | Successful: %d | Failed: %d\n\n",
			len(entry.Deliveries),
			successful,
			failed,
		)
	}

	fmt.Fprintln(w, "Use 'messenger history show <id>' for details.")
}

// printHistoryEntry displays a message and all delivery results.
func printHistoryEntry(entry database.HistoryEntry, w io.Writer) {
	fmt.Fprintf(w, "Message #%d\n", entry.Message.ID)

	fmt.Fprintf(
		w,
		"Created at: %s\n",
		entry.Message.CreatedAt.Local().Format(
			"2006-01-02 15:04:05 MST",
		),
	)

	fmt.Fprintf(w, "\nMessage:\n%q\n", entry.Message.Content)

	fmt.Fprintf(
		w,
		"\nDeliveries (%d):\n\n",
		len(entry.Deliveries),
	)

	for _, delivery := range entry.Deliveries {
		fmt.Fprintf(
			w,
			"  [%s] %s\n",
			strings.ToUpper(string(delivery.Status)),
			delivery.Destination,
		)

		fmt.Fprintf(w, "    Platform: %s\n", delivery.Platform)
		fmt.Fprintf(w, "    Duration: %s\n", delivery.Duration)

		if delivery.ErrorKind != "" {
			fmt.Fprintf(w, "    Error kind: %q\n", delivery.ErrorKind)
		}

		if delivery.ErrorMessage != "" {
			fmt.Fprintf(w, "    Error: %q\n", delivery.ErrorMessage)
		}

		if delivery.StatusCode > 0 {
			fmt.Fprintf(w, "    HTTP status: %d\n", delivery.StatusCode)
		}

		fmt.Fprintln(w)
	}
}

// messagePreview creates a Unicode-safe single-line message preview.
func messagePreview(content string, maxLength int) string {
	content = strings.Join(strings.Fields(content), " ")

	if maxLength <= 0 {
		return ""
	}

	characters := []rune(content)

	if len(characters) <= maxLength {
		return content
	}

	return string(characters[:maxLength-1]) + "…"
}

// saveDeliveryHistory converts a delivery report into database records.
func saveDeliveryHistory(
	ctx context.Context,
	repository *database.HistoryRepository,
	message string,
	createdAt time.Time,
	report service.DeliveryReport,
	targetMap map[string]destination.Target,
) (int64, error) {
	deliveries := make([]database.Delivery, 0, len(report.Results))

	recordedAt := time.Now().UTC()

	for _, result := range report.Results {
		target, exists := targetMap[result.Platform]
		if !exists {
			return 0, fmt.Errorf(
				"unknown destination in delivery report",
			)
		}

		delivery := database.Delivery{
			Destination: target.Name,
			Platform:    target.Platform,
			Status:      database.StatusSuccess,
			Duration:    result.Duration,
			CreatedAt:   recordedAt,
		}

		if !result.IsSuccess() {
			delivery.Status = database.StatusFailed

			var deliveryError *messenger.DeliveryError

			if errors.As(result.Error, &deliveryError) &&
				deliveryError != nil {
				delivery.ErrorKind = string(deliveryError.Kind)
				delivery.ErrorMessage = deliveryError.Message
				delivery.StatusCode = deliveryError.StatusCode
			} else {
				delivery.ErrorKind = string(messenger.ErrorUnknown)
				delivery.ErrorMessage = "Unexpected delivery error"
			}
		}

		deliveries = append(deliveries, delivery)
	}

	return repository.Save(
		ctx,
		database.Message{
			Content:   message,
			CreatedAt: createdAt,
		},
		deliveries,
	)
}

// printHistoryHelp displays history command usage.
func printHistoryHelp(w io.Writer) {
	fmt.Fprint(w, `View and manage message delivery history.

Usage:
  messenger history [options]
  messenger history list [options]
  messenger history show <id>
  messenger history delete <id>

Options:
  --limit <number>       Maximum number of messages (default: 10)
  --platform <name>      Filter by messaging platform
  --destination <name>   Filter by destination name
  --status <status>      Filter by success or failed

Examples:
  messenger history
  messenger history --limit 20
  messenger history --platform telegram
  messenger history --destination telegram-dev
  messenger history --status failed
  messenger history --platform discord --status failed
  messenger history show 1
  messenger history delete 1

Database:
  data/messengerhub.db

Deletion removes local history only.
It does not delete messages from remote messaging platforms.
`)
}
