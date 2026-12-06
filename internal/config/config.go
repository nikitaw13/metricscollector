package config

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Duration unmarshals a JSON string such as "7s" into a time.Duration.
type Duration time.Duration

// UnmarshalJSON parses a duration string and rejects any other JSON value.
func (d *Duration) UnmarshalJSON(data []byte) error {
	var str string
	err := json.Unmarshal(data, &str)
	if err != nil {
		return fmt.Errorf("duration must be a string such as \"7s\": %w", err)
	}

	parsed, err := time.ParseDuration(str)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", str, err)
	}
	*d = Duration(parsed)
	return nil
}

// SecondsFlag adapts a whole number of seconds to the flag.Value interface.
type SecondsFlag struct {
	duration *time.Duration
}

// NewSecondsFlag makes a flag that stores a whole number of seconds into d.
func NewSecondsFlag(d *time.Duration) SecondsFlag {
	return SecondsFlag{duration: d}
}

// String implements flag.Value; it renders the current interval in seconds.
func (f SecondsFlag) String() string {
	if f.duration == nil {
		return "0"
	}
	return strconv.Itoa(int(*f.duration / time.Second))
}

// Set implements flag.Value; it accepts a whole number of seconds.
func (f SecondsFlag) Set(value string) error {
	seconds, err := strconv.Atoi(value)

	if err != nil {
		return fmt.Errorf("interval must be a whole number of seconds: %w", err)
	}

	*f.duration = time.Duration(seconds) * time.Second
	return nil
}

// FindConfigArg extracts the -c/-config flag value from args in any notation.
func FindConfigArg(args []string) string {
	for i, arg := range args {
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		isConfig := name == "c" || name == "config"

		if !isConfig {
			continue
		}

		if hasValue {
			return value
		}

		// "-c value": take the next token
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			return args[i+1]
		}
	}
	return ""
}
