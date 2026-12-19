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
	if arg0 != "" && !strings.Contains(arg0, "://") {
		collector.addPath(arg0)
	}

	if !isScriptRuntime(exeBase) && !isScriptRuntime(filepath.Base(arg0)) {
		return
	}
	scriptArg := findScriptArg(rawArgs[1:])
	if scriptArg == "" {
		return
	}
	collector.addPath(scriptArg)
	if filepath.Base(scriptArg) == "app.asar" {
		addElectronAppDir(scriptArg, collector)
	}
}

func findScriptArg(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "" || arg == "--" {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			switch arg {
			case "-c", "-e", "--eval", "-p", "--print":
				return ""
			case "-m":
				if i+1 < len(args) && isSafeModuleArg(args[i+1]) {
					return args[i+1]
				}
				return ""
			default:
				continue
			}
		}
		if isSafePathArg(arg) {
			return arg
		}
		return ""
	}
	return ""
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

func isScriptRuntime(base string) bool {
	switch base {
	case "sh", "bash", "dash", "zsh", "fish", "ksh",
		"python", "python2", "python3",
		"node", "nodejs", "deno", "bun",
		"ruby", "perl", "electron":
		return true
	}
	if strings.HasPrefix(base, "python2.") || strings.HasPrefix(base, "python3.") {
		return true
	}
	if rest, ok := strings.CutPrefix(base, "electron"); ok && isDigits(rest) {
		return true
	}
	return false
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

func isSafePathArg(arg string) bool {
	return strings.Contains(arg, "/") &&
		!strings.Contains(arg, "://") &&
		!strings.ContainsAny(arg, " \t\n\r")
}

func isSafeModuleArg(arg string) bool {
	return arg != "" &&
		!strings.HasPrefix(arg, "-") &&
		!strings.Contains(arg, "://") &&
		!strings.ContainsAny(arg, " \t\n\r")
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
