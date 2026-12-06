package logging

import "testing"

// TestColorAllowed covers the environment overrides for ANSI color.
func TestColorAllowed(t *testing.T) {
	env := func(values map[string]string) func(string) (string, bool) {
		return func(key string) (string, bool) {
			value, ok := values[key]
			return value, ok
		}
	}

	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"plain environment", nil, true},
		{"NO_COLOR set", map[string]string{"NO_COLOR": "1"}, false},
		{"NO_COLOR set to empty", map[string]string{"NO_COLOR": ""}, false},
		{"CLICOLOR=0", map[string]string{"CLICOLOR": "0"}, false},
		{"CLICOLOR=1", map[string]string{"CLICOLOR": "1"}, true},
		{"TERM=dumb", map[string]string{"TERM": "dumb"}, false},
		{"TERM=xterm-256color", map[string]string{"TERM": "xterm-256color"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := colorAllowed(env(tt.env)); got != tt.want {
				t.Errorf("colorAllowed() = %v, want %v", got, tt.want)
			}
		})
	}
}
