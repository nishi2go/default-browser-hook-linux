package router

import (
	"fmt"
	"regexp"

	"github.com/nishi2go/default-browser-hook-linux/internal/config"
)

const URLPlaceholder = "{url}"

type Router struct {
	defaultBrowser string
	rules          []rule
}

type rule struct {
	label       string
	browser     string
	callerRegex *regexp.Regexp
	urlRegex    *regexp.Regexp
}

type Result struct {
	Browser string
	Rule    string
	Command []string
}

func New(cfg config.Config) (*Router, error) {
	rules := make([]rule, 0, len(cfg.Rules))
	for i, cfgRule := range cfg.Rules {
		compiled := rule{
			label:   cfgRule.Label(i),
			browser: cfgRule.Browser,
		}
		if cfgRule.CallerRegex != "" {
			re, err := regexp.Compile(cfgRule.CallerRegex)
			if err != nil {
				return nil, fmt.Errorf("%s caller_regex is invalid: %w", compiled.label, err)
			}
			compiled.callerRegex = re
		}
		if cfgRule.URLRegex != "" {
			re, err := regexp.Compile(cfgRule.URLRegex)
			if err != nil {
				return nil, fmt.Errorf("%s url_regex is invalid: %w", compiled.label, err)
			}
			compiled.urlRegex = re
		}
		rules = append(rules, compiled)
	}
	return &Router{
		defaultBrowser: cfg.Default,
		rules:          rules,
	}, nil
}

func (r Router) Match(url string, callers []string, browsers map[string][]string) (Result, error) {
	if url == "" {
		return Result{}, fmt.Errorf("url must not be empty")
	}
	for _, rule := range r.rules {
		if rule.matches(url, callers) {
			return result(rule.browser, rule.label, browsers, url)
		}
	}
	return result(r.defaultBrowser, "default", browsers, url)
}

func (r rule) matches(url string, callers []string) bool {
	if r.callerRegex != nil && !matchesCaller(r.callerRegex, callers) {
		return false
	}
	if r.urlRegex != nil && !r.urlRegex.MatchString(url) {
		return false
	}
	return true
}

func matchesCaller(re *regexp.Regexp, callers []string) bool {
	for _, caller := range callers {
		if re.MatchString(caller) {
			return true
		}
	}
	return false
}

func result(browser, label string, browsers map[string][]string, url string) (Result, error) {
	command, ok := browsers[browser]
	if !ok {
		return Result{}, fmt.Errorf("%s references undefined browser %q", label, browser)
	}
	argv := expandURL(command, url)
	return Result{
		Browser: browser,
		Rule:    label,
		Command: argv,
	}, nil
}

func expandURL(command []string, url string) []string {
	argv := make([]string, 0, len(command)+1)
	replaced := false
	for _, arg := range command {
		if arg == URLPlaceholder {
			argv = append(argv, url)
			replaced = true
			continue
		}
		argv = append(argv, arg)
	}
	if !replaced {
		argv = append(argv, url)
	}
	return argv
}
