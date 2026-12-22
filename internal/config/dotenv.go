package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// loadEnvFile reads key-value pairs from a local environment file.
func loadEnvFile(path string) (map[string]string, error) {
	values := make(map[string]string)

	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return values, nil
		}

		return nil, fmt.Errorf("failed to open configuration file: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNumber := 0

	for scanner.Scan() {
		lineNumber++

		line := strings.TrimSpace(
			strings.TrimPrefix(scanner.Text(), "\uFEFF"),
		)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")

		if !found {
			return nil, fmt.Errorf(
				"invalid configuration entry at line %d",
				lineNumber,
			)
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		if !isValidEnvKey(key) {
			return nil, fmt.Errorf(
				"invalid configuration key at line %d",
				lineNumber,
			)
		}

		if strings.HasPrefix(value, `"`) ||
			strings.HasPrefix(value, "'") {
			if len(value) < 2 ||
				value[0] != value[len(value)-1] {
				return nil, fmt.Errorf(
					"invalid quoted value at line %d",
					lineNumber,
				)
			}

			value = value[1 : len(value)-1]
		}

		values[key] = value
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read configuration file: %w", err)
	}

	return values, nil
}

// isValidEnvKey checks whether a configuration key is valid.
func isValidEnvKey(key string) bool {
	if key == "" {
		return false
	}

	for i, char := range key {
		isLetter := char >= 'A' && char <= 'Z' ||
			char >= 'a' && char <= 'z'

		isDigit := char >= '0' && char <= '9'

		if isLetter || char == '_' {
			continue
		}

		if i > 0 && isDigit {
			continue
		}

		return false
	}

	return true
}
