package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/BurntSushi/toml"
)

const appDir = "default-browser-hook"

type Config struct {
	Default  string              `toml:"default"`
	Browsers map[string][]string `toml:"browsers"`
	Rules    []Rule              `toml:"rules"`
}

type Rule struct {
	Name        string `toml:"name"`
	CallerRegex string `toml:"caller_regex"`
	URLRegex    string `toml:"url_regex"`
	Browser     string `toml:"browser"`
}

func DefaultPath() (string, error) {
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		configHome = filepath.Join(home, ".config")
	}
	return filepath.Join(configHome, appDir, "config.toml"), nil
}

func Load(path string) (*Config, error) {
	if path == "" {
		defaultPath, err := DefaultPath()
		if err != nil {
			return nil, err
		}
		path = defaultPath
	}

	var cfg Config
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("config file not found at %s", path)
		}
		return nil, fmt.Errorf("load config %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config %s: %w", path, err)
	}
	return &cfg, nil
}

func (c Config) Validate() error {
	if c.Default == "" {
		return fmt.Errorf("default browser is required")
	}
	if len(c.Browsers) == 0 {
		return fmt.Errorf("at least one browser is required")
	}
	if err := validateBrowser(c.Browsers, "default", c.Default); err != nil {
		return err
	}
	for name, command := range c.Browsers {
		if name == "" {
			return fmt.Errorf("browser name must not be empty")
		}
		if len(command) == 0 || command[0] == "" {
			return fmt.Errorf("browser %q command must not be empty", name)
		}
	}
	for i, rule := range c.Rules {
		label := rule.Label(i)
		if rule.CallerRegex == "" && rule.URLRegex == "" {
			return fmt.Errorf("%s must define caller_regex or url_regex", label)
		}
		if rule.Browser == "" {
			return fmt.Errorf("%s browser is required", label)
		}
		if err := validateBrowser(c.Browsers, label, rule.Browser); err != nil {
			return err
		}
		if rule.CallerRegex != "" {
			if _, err := regexp.Compile(rule.CallerRegex); err != nil {
				return fmt.Errorf("%s caller_regex is invalid: %w", label, err)
			}
		}
		if rule.URLRegex != "" {
			if _, err := regexp.Compile(rule.URLRegex); err != nil {
				return fmt.Errorf("%s url_regex is invalid: %w", label, err)
			}
		}
	}
	return nil
}

func (r Rule) Label(index int) string {
	if r.Name != "" {
		return r.Name
	}
	return fmt.Sprintf("rules[%d]", index)
}

func validateBrowser(browsers map[string][]string, owner, name string) error {
	if _, ok := browsers[name]; !ok {
		return fmt.Errorf("%s references undefined browser %q", owner, name)
	}
	return nil
}
