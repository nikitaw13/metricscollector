package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDurationUnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		data    string
		want    time.Duration
		wantErr bool
	}{
		{"seconds", `"7s"`, 7 * time.Second, false},
		{"minutes and seconds", `"1m30s"`, 90 * time.Second, false},
		{"hours", `"2h"`, 2 * time.Hour, false},
		{"invalid string", `"abc"`, 0, true},
		{"number is rejected", `7000000000`, 0, true},
		{"boolean is rejected", `true`, 0, true},
		{"null is rejected", `null`, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var interval Duration
			err := (&interval).UnmarshalJSON([]byte(tt.data))
			if tt.wantErr {
				require.Error(t, err, "UnmarshalJSON(%s)", tt.data)
				return
			}
			require.NoError(t, err, "UnmarshalJSON(%s)", tt.data)
			assert.Equal(t, tt.want, time.Duration(interval), "UnmarshalJSON(%s)", tt.data)
		})
	}
}

func TestSecondsFlag(t *testing.T) {
	t.Parallel()

	t.Run("set stores whole seconds", func(t *testing.T) {
		t.Parallel()

		var interval time.Duration
		stored := NewSecondsFlag(&interval)

		require.NoError(t, stored.Set("15"))
		assert.Equal(t, 15*time.Second, interval, "interval")
	})

	t.Run("set overwrites previous value", func(t *testing.T) {
		t.Parallel()

		interval := 10 * time.Second
		stored := NewSecondsFlag(&interval)

		require.NoError(t, stored.Set("3"))
		assert.Equal(t, 3*time.Second, interval, "interval")
	})

	t.Run("set rejects a non-number", func(t *testing.T) {
		t.Parallel()

		var interval time.Duration
		stored := NewSecondsFlag(&interval)

		require.Error(t, stored.Set("abc"), "Set(%q)", "abc")
		assert.Zero(t, interval, "interval must stay untouched")
	})

	t.Run("string renders seconds", func(t *testing.T) {
		t.Parallel()

		interval := 300 * time.Second
		stored := NewSecondsFlag(&interval)

		assert.Equal(t, "300", stored.String())
	})

	t.Run("zero flag renders zero", func(t *testing.T) {
		t.Parallel()

		var zeroValue SecondsFlag

		assert.Equal(t, "0", zeroValue.String())
	})
}

func TestFindConfigArg(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"eq notation short", []string{"-c=/etc/app.json"}, "/etc/app.json"},
		{"eq notation long", []string{"--config=/etc/app.json"}, "/etc/app.json"},
		{"separate value short", []string{"-a", "localhost:8080", "-c", "/etc/app.json"}, "/etc/app.json"},
		{"separate value long", []string{"-i", "10", "--config", "/etc/app.json"}, "/etc/app.json"},
		{"flag without value", []string{"-c"}, ""},
		{"next token is a flag", []string{"-c", "-a", "x"}, ""},
		{"other flags ignored", []string{"-a", "x", "-i", "10"}, ""},
		{"no args", nil, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := FindConfigArg(tt.args)
			assert.Equal(t, tt.want, got, "FindConfigArg(%q)", tt.args)
		})
	}
}
