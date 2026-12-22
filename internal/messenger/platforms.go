package messenger

import (
	"fmt"
	"strings"
)

// SupportedPlatforms returns all supported messaging platforms.
func SupportedPlatforms() []string {
	return []string{
		"telegram",
		"discord",
		"slack",
	}
}

// IsSupportedPlatform checks whether a platform is supported.
func IsSupportedPlatform(platform string) bool {
	platform = strings.ToLower(strings.TrimSpace(platform))

	for _, supported := range SupportedPlatforms() {
		if platform == supported {
			return true
		}
	}

	return false
}

// ParsePlatforms parses a comma-separated list of target platforms.
func ParsePlatforms(value string) ([]string, error) {
	value = strings.ToLower(strings.TrimSpace(value))

	if value == "" {
		return nil, fmt.Errorf("target platform is required")
	}

	if value == "all" {
		return SupportedPlatforms(), nil
	}

	parts := strings.Split(value, ",")

	platforms := make([]string, 0, len(parts))
	seen := make(map[string]bool)

	for _, part := range parts {
		platform := strings.TrimSpace(part)

		if platform == "" {
			return nil, fmt.Errorf("platform list contains an empty entry")
		}

		if platform == "all" {
			return nil, fmt.Errorf(
				"'all' cannot be combined with individual platforms",
			)
		}

		if !IsSupportedPlatform(platform) {
			return nil, fmt.Errorf(
				"unsupported platform %q",
				platform,
			)
		}

		if seen[platform] {
			continue
		}

		seen[platform] = true
		platforms = append(platforms, platform)
	}

	return platforms, nil
}
