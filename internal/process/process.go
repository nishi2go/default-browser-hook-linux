package process

import (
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
			return ancestry, err
		}
		ancestry = append(ancestry, entry.matches...)
		pid = entry.parent
	}
	return ancestry, nil
}

type procEntry struct {
	parent  int
	matches []string
}

func processEntry(pid int, procRoot string) (procEntry, error) {
	statPath := filepath.Join(procRoot, strconv.Itoa(pid), "stat")
	stat, err := os.ReadFile(statPath)
	if err != nil {
		return procEntry{}, fmt.Errorf("read %s: %w", statPath, err)
	}
	parent, err := parentPID(string(stat))
	if err != nil {
		return procEntry{}, fmt.Errorf("parse %s: %w", statPath, err)
	}

	matches := make([]string, 0, 2)
	exePath := filepath.Join(procRoot, strconv.Itoa(pid), "exe")
	if exe, err := os.Readlink(exePath); err == nil {
		matches = append(matches, exe, filepath.Base(exe))
	}
	if len(matches) == 0 {
		name := commandName(string(stat))
		if name != "" {
			matches = append(matches, name)
		}
	}
	return procEntry{parent: parent, matches: matches}, nil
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
