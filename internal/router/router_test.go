package router

import (
	"reflect"
	"testing"

	"github.com/nishi2go/default-browser-hook-linux/internal/config"
)

func TestMatch(t *testing.T) {
	cfg := config.Config{
		Default: "chrome",
		Browsers: map[string][]string{
			"chrome":  {"google-chrome", "--new-tab"},
			"firefox": {"firefox", "--new-tab"},
		},
		Rules: []config.Rule{
			{Name: "vscode-youtube", CallerRegex: "code$", URLRegex: "youtube", Browser: "firefox"},
			{Name: "example", URLRegex: "example\\.com", Browser: "firefox"},
			{Name: "vscode", CallerRegex: "code$", Browser: "firefox"},
		},
	}
	rt, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	tests := []struct {
		name    string
		url     string
		callers []string
		want    Result
	}{
		{
			name:    "both conditions match first",
			url:     "https://www.youtube.com/watch?v=1",
			callers: []string{"/usr/bin/code", "code"},
			want: Result{
				Browser: "firefox",
				Rule:    "vscode-youtube",
				Command: []string{"firefox", "--new-tab", "https://www.youtube.com/watch?v=1"},
			},
		},
		{
			name:    "url rule matches",
			url:     "https://example.com",
			callers: []string{"/usr/bin/other"},
			want: Result{
				Browser: "firefox",
				Rule:    "example",
				Command: []string{"firefox", "--new-tab", "https://example.com"},
			},
		},
		{
			name:    "caller rule matches",
			url:     "https://github.com",
			callers: []string{"/usr/bin/code", "code"},
			want: Result{
				Browser: "firefox",
				Rule:    "vscode",
				Command: []string{"firefox", "--new-tab", "https://github.com"},
			},
		},
		{
			name:    "default fallback",
			url:     "mailto:user@other.test",
			callers: []string{"/usr/bin/other"},
			want: Result{
				Browser: "chrome",
				Rule:    "default",
				Command: []string{"google-chrome", "--new-tab", "mailto:user@other.test"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := rt.Match(tt.url, tt.callers, cfg.Browsers)
			if err != nil {
				t.Fatalf("Match() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Match() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestMatchExpandsURLPlaceholder(t *testing.T) {
	cfg := config.Config{
		Default: "chrome-flatpak",
		Browsers: map[string][]string{
			"chrome-flatpak": {
				"/usr/bin/flatpak",
				"run",
				"--branch=stable",
				"--arch=x86_64",
				"--command=/app/bin/chrome",
				"--file-forwarding",
				"com.google.Chrome",
				"@@u",
				URLPlaceholder,
				"@@",
			},
		},
	}
	rt, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := rt.Match("https://github.com", nil, cfg.Browsers)
	if err != nil {
		t.Fatalf("Match() error = %v", err)
	}

	want := Result{
		Browser: "chrome-flatpak",
		Rule:    "default",
		Command: []string{
			"/usr/bin/flatpak",
			"run",
			"--branch=stable",
			"--arch=x86_64",
			"--command=/app/bin/chrome",
			"--file-forwarding",
			"com.google.Chrome",
			"@@u",
			"https://github.com",
			"@@",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Match() = %#v, want %#v", got, want)
	}
}
