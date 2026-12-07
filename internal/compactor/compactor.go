// Package compactor implements deterministic context reduction for agent outputs,
// including ANSI escape sequence stripping, consecutive duplicate line deduplication,
// and head-and-tail windowing with disk spillover.
package compactor

import "strings"

// Compactor executes deterministic context reduction pipelines using a Config.
type Compactor struct {
	config Config
}

// New constructs a Compactor with the specified Config.
func New(cfg Config) *Compactor {
	return &Compactor{
		config: cfg,
	}
}

// Compact processes input by stripping ANSI sequences, deduplicating repeated
// lines, and applying head-and-tail windowing with disk spillover if line count
// exceeds MaxLines.
func (c *Compactor) Compact(input string, id string) (string, error) {
	// If input is empty, return an empty string.
	if input == "" {
		return "", nil
	}

	cleaned := StripANSI(input) // Strip ANSI from input.

	deduped := CollapseRepeatedLines(cleaned) // Deduplicate repeated text from input.

	lines := strings.Split(deduped, "\n") // Split deduped text on new lines.

	// If the length of the cleaned and deduped lines is greater than MaxLines and EnableSpill is true,
	// spillover to the configured directory.
	if len(lines) > c.config.MaxLines {
		return WindowAndSpill(deduped, id, c.config)
	}

	return deduped, nil
}
