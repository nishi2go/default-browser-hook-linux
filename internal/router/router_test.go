package router

import (
	"reflect"
	"strings"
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
			{Name: "vscode-youtube", CallerRegex: "(^|/)code$|(^|/)code-insiders$", URLRegex: "youtube", Browser: "firefox"},
			{Name: "example", URLRegex: "example\\.com", Browser: "firefox"},
			{Name: "vscode-anchored", CallerRegex: "(^|/)code$|(^|/)code-insiders$", Browser: "firefox"},
			{Name: "exact-basename", CallerRegex: "^code$", Browser: "firefox"},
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
			name:    "both conditions match in multi-ancestor slice",
			url:     "https://www.youtube.com/watch?v=1",
			callers: []string{"/usr/bin/kde-open", "kde-open", "/usr/share/code/code", "code", "/usr/lib/systemd/systemd", "systemd"},
			want: Result{
				Browser: "firefox",
				Rule:    "vscode-youtube",
				Command: []string{"firefox", "--new-tab", "https://www.youtube.com/watch?v=1"},
			},
		},
		{
			name:    "anchored caller matches in middle of ancestry",
			url:     "https://github.com",
			callers: []string{"/usr/bin/kde-open", "kde-open", "/usr/share/code/code", "code", "/usr/lib/systemd/systemd", "systemd"},
			want: Result{
				Browser: "firefox",
				Rule:    "vscode-anchored",
				Command: []string{"firefox", "--new-tab", "https://github.com"},
			},
		},
		{
			name:    "anchored caller does not match prefix substring",
			url:     "https://github.com",
			callers: []string{"/usr/bin/code-helper", "code-helper", "/usr/lib/systemd/systemd", "systemd"},
			want: Result{
				Browser: "chrome",
				Rule:    "default",
				Command: []string{"google-chrome", "--new-tab", "https://github.com"},
			},
		},
		{
			name:    "url rule matches with empty callers",
			url:     "https://example.com",
			callers: nil,
			want: Result{
				Browser: "firefox",
				Rule:    "example",
				Command: []string{"firefox", "--new-tab", "https://example.com"},
			},
		},
		{
			name:    "default fallback with empty callers",
			url:     "mailto:user@other.test",
			callers: []string{},
			want: Result{
				Browser: "chrome",
				Rule:    "default",
				Command: []string{"google-chrome", "--new-tab", "mailto:user@other.test"},
			},
		},
		{
			name:    "default fallback with non-matching caller",
			url:     "mailto:user@other.test",
			callers: []string{"/usr/bin/other", "other"},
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

func TestMatchExactBasenameAnchor(t *testing.T) {
	cfg := config.Config{
		Default: "chrome",
		Browsers: map[string][]string{
			"chrome":  {"google-chrome", "--new-tab"},
			"firefox": {"firefox", "--new-tab"},
		},
		Rules: []config.Rule{
			{Name: "exact-code", CallerRegex: "^code$", Browser: "firefox"},
		},
	}
	rt, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	tests := []struct {
		name    string
		callers []string
		want    string
	}{
		{
			name:    "matches exact basename entry",
			callers: []string{"/usr/bin/kde-open", "code", "systemd"},
			want:    "exact-code",
		},
		{
			name:    "does not match code-helper",
			callers: []string{"/usr/bin/code-helper", "code-helper", "systemd"},
			want:    "default",
		},
		{
			name:    "does not match full path only",
			callers: []string{"/usr/share/code/code", "systemd"},
			want:    "default",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := rt.Match("https://github.com", tt.callers, cfg.Browsers)
			if err != nil {
				t.Fatalf("Match() error = %v", err)
			}
			if got.Rule != tt.want {
				t.Fatalf("Match().Rule = %q, want %q", got.Rule, tt.want)
			}
		})
	}
}

func TestMatchErrors(t *testing.T) {
	cfg := config.Config{
		Default: "chrome",
		Browsers: map[string][]string{
			"chrome": {"google-chrome"},
		},
		Rules: []config.Rule{
			{Name: "missing-browser", URLRegex: "example\\.com", Browser: "firefox"},
		},
	}
	rt, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	tests := []struct {
		name     string
		url      string
		browsers map[string][]string
		wantErr  string
	}{
		{
			name:     "empty url",
			url:      "",
			browsers: cfg.Browsers,
			wantErr:  "url must not be empty",
		},
		{
			name:     "undefined rule browser",
			url:      "https://example.com",
			browsers: cfg.Browsers,
			wantErr:  `missing-browser references undefined browser "firefox"`,
		},
		{
			name:     "undefined default browser",
			url:      "https://github.com",
			browsers: map[string][]string{},
			wantErr:  `default references undefined browser "chrome"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rt.Match(tt.url, []string{"systemd"}, tt.browsers)
			if err == nil {
				t.Fatalf("Match() error = nil, want containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Match() error = %q, want containing %q", err.Error(), tt.wantErr)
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
