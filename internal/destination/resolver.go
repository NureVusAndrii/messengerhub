package destination

import (
	"fmt"
	"strings"
)

// Resolve expands a comma-separated target expression.
func (r *Registry) Resolve(expression string) ([]Target, error) {
	if strings.TrimSpace(expression) == "" {
		return nil, fmt.Errorf("target expression cannot be empty")
	}

	targets := make([]Target, 0)
	seen := make(map[string]bool)
	visiting := make(map[string]bool)

	for _, part := range strings.Split(expression, ",") {
		name := strings.ToLower(strings.TrimSpace(part))

		if name == "" {
			return nil, fmt.Errorf("target name cannot be empty")
		}

		if err := r.resolveTarget(
			name,
			&targets,
			seen,
			visiting,
		); err != nil {
			return nil, err
		}
	}

	return targets, nil
}

// resolveTarget recursively expands a target or group.
func (r *Registry) resolveTarget(
	name string,
	targets *[]Target,
	seen map[string]bool,
	visiting map[string]bool,
) error {
	if name == "all" {
		for _, platform := range BuiltinPlatforms() {
			if err := r.resolveTarget(
				platform,
				targets,
				seen,
				visiting,
			); err != nil {
				return err
			}
		}

		return nil
	}

	if seen[name] {
		return nil
	}

	if IsBuiltinPlatform(name) {
		*targets = append(*targets, Target{
			Name:     name,
			Platform: name,
			Builtin:  true,
		})

		seen[name] = true
		return nil
	}

	if item, exists := r.Destinations[name]; exists {
		*targets = append(*targets, Target{
			Name:        name,
			Platform:    item.Platform,
			Destination: item,
		})

		seen[name] = true
		return nil
	}

	members, exists := r.Groups[name]
	if !exists {
		return fmt.Errorf("unknown target %q", name)
	}

	if visiting[name] {
		return fmt.Errorf("circular group reference involving %q", name)
	}

	visiting[name] = true
	defer delete(visiting, name)

	for _, member := range members {
		member = strings.ToLower(strings.TrimSpace(member))

		if member == "" {
			return fmt.Errorf("group %q contains an empty target", name)
		}

		if err := r.resolveTarget(
			member,
			targets,
			seen,
			visiting,
		); err != nil {
			return err
		}
	}

	seen[name] = true

	return nil
}
