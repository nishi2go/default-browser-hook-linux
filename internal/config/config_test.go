package config

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr string
	}{
		{
			name: "valid default only",
			config: Config{
				Default:  "chrome",
				Browsers: map[string][]string{"chrome": {"google-chrome"}},
			},
		},
		{
			name: "missing default",
			config: Config{
				Browsers: map[string][]string{"chrome": {"google-chrome"}},
			},
			wantErr: "default browser is required",
		},
		{
			name: "undefined default browser",
			config: Config{
				Default:  "firefox",
				Browsers: map[string][]string{"chrome": {"google-chrome"}},
			},
			wantErr: `default references undefined browser "firefox"`,
		},
		{
			name: "empty browser command",
			config: Config{
				Default:  "chrome",
				Browsers: map[string][]string{"chrome": {}},
			},
			wantErr: `browser "chrome" command must not be empty`,
		},
		{
			name: "rule without matcher",
			config: Config{
				Default:  "chrome",
				Browsers: map[string][]string{"chrome": {"google-chrome"}},
				Rules:    []Rule{{Browser: "chrome"}},
			},
			wantErr: "rules[0] must define caller_regex or url_regex",
		},
		{
			name: "invalid rule regex",
			config: Config{
				Default:  "chrome",
				Browsers: map[string][]string{"chrome": {"google-chrome"}},
				Rules:    []Rule{{Name: "bad", URLRegex: "[", Browser: "chrome"}},
			},
			wantErr: "bad url_regex is invalid",
		},
		{
			name: "undefined rule browser",
			config: Config{
				Default:  "chrome",
				Browsers: map[string][]string{"chrome": {"google-chrome"}},
				Rules:    []Rule{{URLRegex: "example", Browser: "firefox"}},
			},
			wantErr: `rules[0] references undefined browser "firefox"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() error = nil, want %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate() error = %q, want containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func TestRuleLabel(t *testing.T) {
	tests := []struct {
		name string
		rule Rule
		want string
	}{
		{name: "named rule", rule: Rule{Name: "youtube"}, want: "youtube"},
		{name: "unnamed rule", rule: Rule{}, want: "rules[3]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rule.Label(3); got != tt.want {
				t.Fatalf("Label() = %q, want %q", got, tt.want)
			}
		})
	}
}
