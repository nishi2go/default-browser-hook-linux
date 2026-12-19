package process

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type AncestryProvider interface {
	Ancestry() ([]string, error)
}

type linuxProc struct{}

func NewLinuxProc() AncestryProvider {
	return linuxProc{}
}

func (linuxProc) Ancestry() ([]string, error) {
	return ancestryFrom(os.Getppid(), "/proc")
}

func ancestryFrom(pid int, procRoot string) ([]string, error) {
	var ancestry []string
	seen := map[int]bool{}
	for pid > 1 {
		if seen[pid] {
			return ancestry, fmt.Errorf("cycle detected in process ancestry at pid %d", pid)
		}
		seen[pid] = true

		entry, err := processEntry(pid, procRoot)
		if err != nil {
			if isUnreadableProcess(err, procRoot) {
				return ancestry, nil
			}
			return ancestry, err
		}
		ancestry = append(ancestry, entry.matches...)
		pid = entry.parent
	}
	return ancestry, nil
}

func isUnreadableProcess(err error, procRoot string) bool {
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(procRoot); statErr == nil {
			return true
		}
	}
	return false
}

type procEntry struct {
	parent  int
	matches []string
}

func processEntry(pid int, procRoot string) (procEntry, error) {
	pidDir := filepath.Join(procRoot, strconv.Itoa(pid))
	statPath := filepath.Join(pidDir, "stat")
	stat, err := os.ReadFile(statPath)
	if err != nil {
		return procEntry{}, fmt.Errorf("read %s: %w", statPath, err)
	}
	parent, err := parentPID(string(stat))
	if err != nil {
		return procEntry{}, fmt.Errorf("parse %s: %w", statPath, err)
	}

	collector := newMatchCollector()
	exeBase := ""
	exePath := filepath.Join(pidDir, "exe")
	if exe, err := os.Readlink(exePath); err == nil {
		exe = strings.TrimSuffix(exe, " (deleted)")
		collector.addPath(exe)
		exeBase = filepath.Base(exe)
	}
	if name := commandName(string(stat)); name != "" {
		collector.add(name)
	}
	addCmdlineMatches(filepath.Join(pidDir, "cmdline"), exeBase, collector)

	return procEntry{parent: parent, matches: collector.values}, nil
}

type matchCollector struct {
	seen   map[string]bool
	values []string
}

func newMatchCollector() *matchCollector {
	return &matchCollector{seen: map[string]bool{}}
}

func (c *matchCollector) add(v string) {
	if v == "" || v == "." || v == "/" || c.seen[v] {
		return
	}
	c.seen[v] = true
	c.values = append(c.values, v)
}

func (c *matchCollector) addPath(p string) {
	if p == "" || p == "." || p == "/" {
		return
	}
	c.add(p)
	c.add(filepath.Base(p))
}

func addCmdlineMatches(cmdlinePath, exeBase string, collector *matchCollector) {
	data, err := os.ReadFile(cmdlinePath)
	if err != nil {
		return
	}
	trimmed := strings.TrimRight(string(data), "\x00")
	if trimmed == "" {
		return
	}
	rawArgs := strings.Split(trimmed, "\x00")
	if len(rawArgs) == 0 || rawArgs[0] == "" {
		return
	}

	arg0 := rawArgs[0]
	if strings.ContainsAny(arg0, " \t\n\r") {
		fields := strings.Fields(arg0)
		if len(fields) > 0 {
			arg0 = strings.TrimSuffix(fields[0], ":")
		} else {
			arg0 = ""
		}
	}
	arg0 = strings.TrimPrefix(arg0, "-")
	if arg0 != "" && !hasURIScheme(arg0) {
		collector.addPath(arg0)
	}

	kind := detectRuntime(exeBase)
	if kind == runtimeNone {
		kind = detectRuntime(filepath.Base(arg0))
	}
	if kind == runtimeNone {
		return
	}
	scriptArg := findScriptArg(kind, rawArgs[1:])
	if scriptArg == "" {
		return
	}
	collector.addPath(scriptArg)
	if filepath.Base(scriptArg) == "app.asar" {
		addElectronAppDir(scriptArg, collector)
	}
}

type runtimeKind int

const (
	runtimeNone runtimeKind = iota
	runtimeShell
	runtimePython
	runtimeNode
	runtimeDeno
	runtimeBun
	runtimeRuby
	runtimePerl
	runtimeElectron
)

type optAction int

const (
	optSkip optAction = iota
	optConsumeNext
	optStop
	optTarget
)

func findScriptArg(kind runtimeKind, args []string) string {
	endOfOptions := false
	usedSubcmd := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "" {
			continue
		}
		if arg == "-" {
			return ""
		}
		if !endOfOptions && arg == "--" {
			endOfOptions = true
			continue
		}
		if !endOfOptions && kind == runtimeShell && strings.HasPrefix(arg, "+") {
			if arg == "+o" || arg == "+O" {
				i++
			}
			continue
		}
		if !endOfOptions && strings.HasPrefix(arg, "-") {
			action, target := classifyRuntimeOption(kind, arg, args, i)
			switch action {
			case optStop:
				return ""
			case optTarget:
				return target
			case optConsumeNext:
				i++
			}
			continue
		}
		if !endOfOptions && !usedSubcmd && (kind == runtimeDeno || kind == runtimeBun) {
			action := classifySubcommand(kind, arg)
			switch action {
			case optSkip:
				usedSubcmd = true
				continue
			case optStop:
				return ""
			}
		}
		if isSafeScriptArg(arg) {
			return arg
		}
		return ""
	}
	return ""
}

func classifySubcommand(kind runtimeKind, arg string) optAction {
	switch kind {
	case runtimeDeno:
		switch arg {
		case "run", "serve":
			return optSkip
		case "eval", "repl", "test", "bench", "compile", "fmt", "lint",
			"check", "doc", "info", "init", "add", "remove", "install",
			"uninstall", "publish", "task", "upgrade", "completions",
			"types", "jupyter", "clean", "coverage", "outdated", "audit":
			return optStop
		}
	case runtimeBun:
		switch arg {
		case "run":
			return optSkip
		case "eval", "repl", "test", "init", "create", "install", "i",
			"add", "a", "remove", "rm", "update", "outdated", "link",
			"unlink", "pm", "build", "x", "exec", "upgrade", "completions",
			"patch", "audit", "why", "info":
			return optStop
		}
	}
	return optTarget
}

func classifyRuntimeOption(kind runtimeKind, arg string, args []string, i int) (optAction, string) {
	switch kind {
	case runtimeShell:
		return classifyShellOption(arg)
	case runtimePython:
		return classifyPythonOption(arg, args, i)
	case runtimeNode, runtimeElectron:
		return classifyNodeOrElectronOption(kind, arg, args, i)
	case runtimeDeno:
		return classifyDenoOption(arg)
	case runtimeBun:
		return classifyBunOption(arg)
	case runtimeRuby:
		return classifyRubyOption(arg)
	case runtimePerl:
		return classifyPerlOption(arg)
	default:
		return optSkip, ""
	}
}

func classifyShellOption(arg string) (optAction, string) {
	if strings.HasPrefix(arg, "--") {
		if arg == "--command" || strings.HasPrefix(arg, "--command=") {
			return optStop, ""
		}
		if !strings.Contains(arg, "=") {
			switch arg {
			case "--rcfile", "--init-file", "--init-command":
				return optConsumeNext, ""
			}
		}
		return optSkip, ""
	}
	if arg == "-o" || arg == "-O" {
		return optConsumeNext, ""
	}
	short := arg[1:]
	if strings.ContainsAny(short, "cs") {
		return optStop, ""
	}
	if strings.HasSuffix(short, "o") || strings.HasSuffix(short, "O") {
		return optConsumeNext, ""
	}
	return optSkip, ""
}

func classifyPythonOption(arg string, args []string, i int) (optAction, string) {
	if strings.HasPrefix(arg, "--") {
		if !strings.Contains(arg, "=") && arg == "--check-hash-based-pycs" {
			return optConsumeNext, ""
		}
		return optSkip, ""
	}
	short := arg[1:]
	for j := 0; j < len(short); j++ {
		switch short[j] {
		case 'c':
			return optStop, ""
		case 'm':
			if rest := short[j+1:]; rest != "" {
				if isSafeModuleArg(rest) {
					return optTarget, rest
				}
				return optStop, ""
			}
			if i+1 < len(args) && isSafeModuleArg(args[i+1]) {
				return optTarget, args[i+1]
			}
			return optStop, ""
		case 'W', 'X':
			if short[j+1:] == "" {
				return optConsumeNext, ""
			}
			return optSkip, ""
		}
	}
	return optSkip, ""
}

func classifyNodeOrElectronOption(kind runtimeKind, arg string, args []string, i int) (optAction, string) {
	if strings.HasPrefix(arg, "--") {
		switch arg {
		case "--eval", "--print", "--interactive", "--run":
			return optStop, ""
		}
		if strings.HasPrefix(arg, "--eval=") || strings.HasPrefix(arg, "--print=") || strings.HasPrefix(arg, "--run=") {
			return optStop, ""
		}
		if kind == runtimeElectron {
			if val, ok := strings.CutPrefix(arg, "--app="); ok {
				if isSafeScriptArg(val) {
					return optTarget, val
				}
				return optStop, ""
			}
			if arg == "--app" {
				if i+1 < len(args) && isSafeScriptArg(args[i+1]) {
					return optTarget, args[i+1]
				}
				return optStop, ""
			}
		}
		if !strings.Contains(arg, "=") {
			switch arg {
			case "--require", "--import", "--loader", "--experimental-loader",
				"--mock-loader", "--conditions", "--input-type", "--env-file",
				"--env-file-if-exists", "--redirect-warnings", "--diagnostic-dir",
				"--title", "--watch-path", "--openssl-config", "--icu-data-dir",
				"--v8-pool-size", "--heapsnapshot-signal", "--heapsnapshot-near-heap-limit",
				"--cpu-prof-dir", "--cpu-prof-name", "--cpu-prof-interval",
				"--heap-prof-dir", "--heap-prof-name", "--heap-prof-interval":
				return optConsumeNext, ""
			}
			if kind == runtimeElectron {
				switch arg {
				case "--js-flags", "--user-data-dir", "--ozone-platform",
					"--ozone-platform-hint", "--enable-features", "--disable-features",
					"--lang", "--log-file", "--log-level", "--remote-debugging-port",
					"--inspect-port":
					return optConsumeNext, ""
				}
			}
		}
		return optSkip, ""
	}
	if strings.HasPrefix(arg, "-e") || strings.HasPrefix(arg, "-p") || arg == "-i" {
		return optStop, ""
	}
	if arg == "-r" || arg == "-C" {
		return optConsumeNext, ""
	}
	return optSkip, ""
}

func classifyDenoOption(arg string) (optAction, string) {
	if strings.HasPrefix(arg, "--") {
		if !strings.Contains(arg, "=") {
			switch arg {
			case "--config", "--import-map", "--lock", "--cert", "--location",
				"--seed", "--v8-flags", "--log-level", "--env-file", "--ext":
				return optConsumeNext, ""
			}
		}
		return optSkip, ""
	}
	if arg == "-c" || arg == "-L" {
		return optConsumeNext, ""
	}
	return optSkip, ""
}

func classifyBunOption(arg string) (optAction, string) {
	if strings.HasPrefix(arg, "--") {
		if arg == "--eval" || arg == "--print" || strings.HasPrefix(arg, "--eval=") || strings.HasPrefix(arg, "--print=") {
			return optStop, ""
		}
		if !strings.Contains(arg, "=") {
			switch arg {
			case "--config", "--preload", "--import", "--cwd", "--env-file",
				"--conditions", "--tsconfig-override", "--origin", "--port",
				"--define", "--loader", "--elide-lines":
				return optConsumeNext, ""
			}
		}
		return optSkip, ""
	}
	if strings.HasPrefix(arg, "-e") || strings.HasPrefix(arg, "-p") {
		return optStop, ""
	}
	if arg == "-c" || arg == "-r" || arg == "-l" {
		return optConsumeNext, ""
	}
	return optSkip, ""
}

func classifyRubyOption(arg string) (optAction, string) {
	if strings.HasPrefix(arg, "--") {
		if !strings.Contains(arg, "=") {
			switch arg {
			case "--encoding", "--external-encoding", "--internal-encoding":
				return optConsumeNext, ""
			}
		}
		return optSkip, ""
	}
	short := arg[1:]
	for j := 0; j < len(short); j++ {
		switch short[j] {
		case 'e':
			return optStop, ""
		case 'I', 'r', 'C', 'E', 'F', 'K':
			if short[j+1:] == "" {
				return optConsumeNext, ""
			}
			return optSkip, ""
		}
	}
	return optSkip, ""
}

func classifyPerlOption(arg string) (optAction, string) {
	if strings.HasPrefix(arg, "--") {
		return optSkip, ""
	}
	short := arg[1:]
	for j := 0; j < len(short); j++ {
		switch short[j] {
		case 'e', 'E':
			return optStop, ""
		case 'I':
			if short[j+1:] == "" {
				return optConsumeNext, ""
			}
			return optSkip, ""
		case 'M', 'm', 'F', 'D', 'x', 'i':
			return optSkip, ""
		}
	}
	return optSkip, ""
}

func addElectronAppDir(asarPath string, collector *matchCollector) {
	dir := filepath.Dir(asarPath)
	if filepath.Base(dir) == "resources" {
		dir = filepath.Dir(dir)
	}
	switch filepath.Base(dir) {
	case "", ".", "/", "lib", "lib64", "share", "usr", "opt":
		return
	default:
		collector.addPath(dir)
	}
}

func detectRuntime(base string) runtimeKind {
	switch base {
	case "sh", "bash", "dash", "zsh", "fish", "ksh":
		return runtimeShell
	case "python", "python2", "python3":
		return runtimePython
	case "node", "nodejs":
		return runtimeNode
	case "deno":
		return runtimeDeno
	case "bun":
		return runtimeBun
	case "ruby":
		return runtimeRuby
	case "perl":
		return runtimePerl
	case "electron":
		return runtimeElectron
	}
	if strings.HasPrefix(base, "python2.") || strings.HasPrefix(base, "python3.") {
		return runtimePython
	}
	if rest, ok := strings.CutPrefix(base, "electron"); ok && isDigits(rest) {
		return runtimeElectron
	}
	return runtimeNone
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func hasURIScheme(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon <= 0 {
		return false
	}
	c0 := s[0]
	if !isASCIIAlpha(c0) {
		return false
	}
	for i := 1; i < colon; i++ {
		c := s[i]
		if !isASCIIAlpha(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isSafeScriptArg(arg string) bool {
	return arg != "" &&
		arg != "-" &&
		arg != "." &&
		arg != ".." &&
		!hasURIScheme(arg) &&
		!strings.ContainsAny(arg, " \t\n\r")
}

func isSafeModuleArg(arg string) bool {
	return isSafeScriptArg(arg) && !strings.HasPrefix(arg, "-")
}

func parentPID(stat string) (int, error) {
	closeParen := strings.LastIndex(stat, ")")
	if closeParen == -1 || closeParen+2 >= len(stat) {
		return 0, fmt.Errorf("invalid stat format")
	}
	fields := strings.Fields(stat[closeParen+2:])
	if len(fields) < 2 {
		return 0, fmt.Errorf("stat has too few fields")
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, fmt.Errorf("parse parent pid: %w", err)
	}
	return ppid, nil
}

func commandName(stat string) string {
	openParen := strings.Index(stat, "(")
	closeParen := strings.LastIndex(stat, ")")
	if openParen == -1 || closeParen <= openParen {
		return ""
	}
	return stat[openParen+1 : closeParen]
}
