# MessengerHub CLI

MessengerHub is a Go command-line application for sending notifications to Telegram, Discord, and Slack. It provides a consistent command interface for team updates, build notifications, and operational alerts, while keeping platform credentials and delivery history local.

## Features

- Send messages to one or more messaging platforms concurrently using goroutines.
- Configure named destinations and nested groups without hard-coding credentials.
- Use plain text or a supported subset of Markdown.
- Add notification levels: `info`, `success`, `warning`, and `error`.
- Inspect delivery results, durations, API errors, and rate-limit information.
- Store message and delivery history locally in SQLite, with filtering and deletion.
- Skip history storage for individual messages.
- Run automated tests without real messaging credentials or live API calls.

## Getting started

### Requirements

- Go SDK compatible with the version specified in `go.mod`.
- Internet access for the initial dependency download and live message delivery.
- A Telegram bot, Discord incoming webhook, or Slack incoming webhook for each platform you intend to use.

The SQLite driver is `modernc.org/sqlite`, which does not require CGO for the normal build.

### Build on Windows (PowerShell)

From the repository root:

```powershell
go mod download
New-Item -ItemType Directory -Force bin | Out-Null
go build -o bin/messenger.exe ./cmd/messenger
.\bin\messenger.exe --help
.\bin\messenger.exe --version
```

### Build on Linux or macOS

```sh
go mod download
mkdir -p bin
go build -o bin/messenger ./cmd/messenger
./bin/messenger --help
```

The following examples use `messenger` as the executable name. On Windows, replace it with `.\bin\messenger.exe` unless the executable is on your `PATH`.

## Configuration

Copy the example configuration files from the repository root:

```powershell
Copy-Item .env.example .env
Copy-Item targets.example.json targets.json
```

On Linux or macOS, use `cp .env.example .env` and `cp targets.example.json targets.json` instead.

Do not overwrite an existing configuration when upgrading. The files are read relative to the current working directory. Values from process environment variables take precedence over values in `.env`, including explicitly empty environment variables. Only configure the platforms you intend to use.

| Variable | Description |
| --- | --- |
| `TELEGRAM_BOT_TOKEN` | Telegram Bot API token |
| `TELEGRAM_CHAT_ID` | Default Telegram chat ID |
| `DISCORD_WEBHOOK_URL` | Default Discord incoming webhook URL |
| `SLACK_WEBHOOK_URL` | Default Slack incoming webhook URL |

### Platform setup

- **Telegram:** Create a bot using BotFather, grant it access to the intended destination, and obtain its chat ID. Set the bot token and chat ID in `.env`. See the [Telegram Bot API](https://core.telegram.org/bots/api).
- **Discord:** Create an incoming webhook for the intended channel using its integration settings (appropriate permissions are required). Store the webhook URL. See the [Discord webhook documentation](https://discord.com/developers/docs/resources/webhook).
- **Slack:** Configure an incoming webhook for a Slack app and authorize it for the intended channel. Store the webhook URL. See the [Slack incoming webhooks guide](https://api.slack.com/messaging/webhooks).

Never share the contents of `.env`, your bot tokens, or webhook URLs. If a credential is exposed, revoke or rotate it.

### Named destinations and groups

`targets.json` stores references to environment variable names, not the credential values. For example:

```json
{
  "destinations": {
    "telegram-dev": {
      "platform": "telegram",
      "token_env": "TELEGRAM_BOT_TOKEN",
      "chat_id_env": "TELEGRAM_DEV_CHAT_ID"
    },
    "discord-dev": {
      "platform": "discord",
      "webhook_env": "DISCORD_DEV_WEBHOOK_URL"
    },
    "slack-dev": {
      "platform": "slack",
      "webhook_env": "SLACK_DEV_WEBHOOK_URL"
    }
  },
  "groups": {
    "developers": ["telegram-dev", "discord-dev", "slack-dev"],
    "team": ["developers"]
  }
}
```

Add the corresponding custom variables to `.env` or the process environment. For example, `TELEGRAM_DEV_CHAT_ID` is a destination-specific chat ID and `DISCORD_DEV_WEBHOOK_URL` is a destination-specific webhook. They are distinct from the default variables unless configured with the same values. A configured group is not sufficient on its own: every selected destination needs its referenced credentials.

Built-in platform names and `all` are reserved. Groups may reference built-in platforms, named destinations, or other groups. Cyclic group references and unknown names are rejected. Duplicate resolved names are removed; aliases that point to the same physical channel are still distinct destinations. `all` selects the three built-in platforms, not every custom destination.

## Usage

### Command overview

| Command | Purpose |
| --- | --- |
| `messenger send --to <targets> --message <text>` | Deliver a message |
| `messenger targets list` | List available targets |
| `messenger targets show <name>` | Inspect a destination or group |
| `messenger history` | List recent messages |
| `messenger history show <id>` | Inspect a stored message and its delivery results |
| `messenger history delete <id>` | Delete a stored message locally |
| `messenger --help` | Display global help |
| `messenger --version` | Display the CLI version |

### Send a message

```sh
messenger send --to telegram --message "Hello, world!"
messenger send --to "telegram,discord" --message "Deployment complete"
messenger send --to all --message "System update"
messenger send --to developers --message "Build successful"
```

Use a comma-separated target expression to combine platforms, destinations, and groups. Quotes around the expression are recommended, particularly in PowerShell.

### Format messages and specify importance

```sh
messenger send --to developers --message "**Build successful**" --format markdown --level success
messenger send --to discord --message "High memory usage" --level warning
messenger send --to telegram --message "Service unavailable" --level error
```

| Option | Values |
| --- | --- |
| `--format` | `plain` (default), `markdown` |
| `--level` | `info`, `success`, `warning`, `error` (omit for no prefix) |
| `--no-history` | Skip saving this message and its delivery results locally |

Markdown mode supports a limited set of formatting constructs, such as bold, italics, strikethrough, inline code, and code blocks. MessengerHub converts supported constructs for the selected platform; it is not a full CommonMark implementation. Rendering may differ between messaging applications, and plain mode does not request MessengerHub's Markdown conversion.

Notification levels add a visual text prefix. They do not change platform delivery priority or guarantee a notification on the recipient's device.

### History

```sh
messenger history
messenger history --limit 20
messenger history --platform telegram
messenger history --status failed
messenger history show 1
messenger history delete 1
messenger send --to telegram --message "Private test" --no-history
```

The default database is `data/messengerhub.db`. It stores the submitted message (including any notification prefix) and per-destination delivery results. The database is local and is not encrypted. Deleting a history entry does not delete messages already sent to external platforms. `--no-history` does not prevent the shell, operating system, recipient platform, or external infrastructure from recording message contents.

### Delivery results and exit codes

Each delivery is reported independently, together with a total count, number of successes and failures, and overall duration. A success means the messaging API acknowledged the request, not that a recipient read the message.

| Exit code | Meaning |
| --- | --- |
| `0` | Command completed successfully |
| `1` | Configuration, delivery, database, or other operational failure |
| `2` | Invalid command, arguments, or target selection |

Partial delivery failures return a nonzero exit code. A rate-limit error may include a retry-after duration. MessengerHub does not automatically retry failed deliveries. If history storage fails after delivery attempts, do not resend automatically: some messages may already have reached their destinations.

## Architecture

```text
CLI command
    |
    +-- Configuration (.env / environment)
    +-- Destination registry (targets.json)
    +-- Notification level and message format
    |
    v
Messenger service (concurrent delivery)
    |-- Telegram client --> Telegram Bot API
    |-- Discord client  --> Discord webhook
    |-- Slack client    --> Slack webhook
    |
    v
Delivery report + optional SQLite history
```

| Package | Responsibility |
| --- | --- |
| `cmd/messenger` | Application entry point |
| `internal/cli` | Command parsing, orchestration, and output |
| `internal/config` | Credential and configuration loading |
| `internal/destination` | Named destinations, groups, and resolution |
| `internal/messenger` | Platform clients, HTTP communication, delivery errors |
| `internal/service` | Concurrent message delivery and result aggregation |
| `internal/database` | Local SQLite history |
| `internal/formatter` | Message formatting and platform-specific conversion |
| `internal/notification` | Notification level validation and prefixes |

The messenger interface allows the service to remain independent of individual platform implementations. A client factory selects the appropriate implementation. Named destinations resolve credentials through the same configuration lookup as built-in platforms.

## Development and testing

Run from the repository root:

```sh
go fmt ./...
go vet ./...
go test -v ./...
go test -cover ./...
go test "-coverprofile=coverage.out" ./...
go tool cover "-func=coverage.out"
go build ./...
```

On a supported platform with the race detector's prerequisites installed, run `go test -race ./...` as well. A GitHub Actions workflow runs static analysis, tests and builds on Windows and Linux, plus the race detector on Linux.

Tests cover configuration, target resolution, notification formatting, platform HTTP request and response handling, delivery orchestration, and history. The client tests replace the HTTP transport with deterministic responses, so they do not contact real messaging services. CLI history integration tests use a temporary working directory and a temporary SQLite database. Real credentials are not required for these tests.

For an optional manual integration check, configure a test channel you control, send a harmless message, and inspect its history entry. Verify both formatting and delivery in the recipient application.

## Security and privacy

- Keep `.env`, local `targets.json`, `data/`, binaries, and generated coverage files out of version control.
- Store credential references, not secrets, in example configuration and source code.
- Protect local configuration and database files with appropriate filesystem permissions.
- Do not use the CLI to send confidential content unless the chosen destinations and retention settings are appropriate.
- Use `--no-history` when local SQLite retention is not desired.

## Scope and limitations

MessengerHub sends outgoing notifications. It is not a full messaging client: it does not receive messages, authenticate as a personal messaging account, track read receipts, or provide guaranteed delivery. Notification rendering and delivery are constrained by the platform APIs, and configuration is required for each destination. Attachments and automatic retries are outside the current scope.

## Version

Current release target: **v1.0.0**.

Developed as an individual Go programming project demonstrating interfaces, concurrent execution, REST API integration, configuration management, SQLite persistence, and automated testing.
