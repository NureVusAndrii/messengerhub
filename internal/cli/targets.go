package cli

import (
	"fmt"
	"io"

	"messengerhub/internal/destination"
)

// runTargets handles destination management commands.
func runTargets(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printTargetsHelp(stdout)
		return 0
	}

	switch args[0] {
	case "help", "--help", "-h":
		printTargetsHelp(stdout)
		return 0

	case "list":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "Error: unexpected arguments.")
			return 2
		}

	case "show":
		if len(args) != 2 {
			fmt.Fprintln(stderr, "Usage: messenger targets show <name>")
			return 2
		}

	default:
		fmt.Fprintf(stderr, "Error: unknown targets command %q\n", args[0])
		return 2
	}

	registry, err := destination.Load(destination.DefaultConfigPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}

	switch args[0] {
	case "list":
		printTargetsList(registry, stdout)
		return 0

	case "show":
		return printTargetDetails(
			registry,
			args[1],
			stdout,
			stderr,
		)
	}

	return 2
}

// printTargetsList displays all available destinations and groups.
func printTargetsList(
	registry *destination.Registry,
	w io.Writer,
) {
	fmt.Fprintln(w, "Available targets")
	fmt.Fprintln(w, "\nBuilt-in platforms:")

	for _, platform := range destination.BuiltinPlatforms() {
		fmt.Fprintf(w, "  %-22s %s\n", platform, "default destination")
	}

	fmt.Fprintln(w, "\nNamed destinations:")

	names := registry.DestinationNames()

	if len(names) == 0 {
		fmt.Fprintln(w, "  No named destinations configured.")
	}

	for _, name := range names {
		item := registry.Destinations[name]

		fmt.Fprintf(
			w,
			"  %-22s %s\n",
			name,
			item.Platform,
		)
	}

	fmt.Fprintln(w, "\nGroups:")

	groups := registry.GroupNames()

	if len(groups) == 0 {
		fmt.Fprintln(w, "  No groups configured.")
	}

	for _, name := range groups {
		targets, _ := registry.Resolve(name)

		fmt.Fprintf(
			w,
			"  %-22s %d destination(s)\n",
			name,
			len(targets),
		)
	}

	fmt.Fprintln(w, "\nUse 'messenger targets show <name>' for details.")
}

// printTargetDetails displays the resolved destinations for a target.
func printTargetDetails(
	registry *destination.Registry,
	name string,
	stdout, stderr io.Writer,
) int {
	targets, err := registry.Resolve(name)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 2
	}

	fmt.Fprintf(stdout, "Target: %s\n", name)
	fmt.Fprintf(stdout, "Destinations: %d\n\n", len(targets))

	for _, target := range targets {
		fmt.Fprintf(stdout, "  %s\n", target.Name)
		fmt.Fprintf(stdout, "    Platform: %s\n", target.Platform)

		if target.Builtin {
			fmt.Fprintln(stdout, "    Type: default destination")
			fmt.Fprintln(stdout)
			continue
		}

		fmt.Fprintln(stdout, "    Type: named destination")

		item := target.Destination

		if item.TokenEnv != "" {
			fmt.Fprintf(stdout, "    Token variable: %s\n", item.TokenEnv)
		}

		if item.ChatIDEnv != "" {
			fmt.Fprintf(stdout, "    Chat ID variable: %s\n", item.ChatIDEnv)
		}

		if item.WebhookEnv != "" {
			fmt.Fprintf(stdout, "    Webhook variable: %s\n", item.WebhookEnv)
		}

		fmt.Fprintln(stdout)
	}

	return 0
}

// printTargetsHelp displays destination command usage.
func printTargetsHelp(w io.Writer) {
	fmt.Fprint(w, `Manage and inspect messaging destinations.

Usage:
  messenger targets <command>

Commands:
  list          List available destinations and groups
  show <name>   Display resolved destination details
  help          Display help information

Configuration:
  targets.json

Examples:
  messenger targets list
  messenger targets show telegram-dev
  messenger targets show developers
`)
}
