package process

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type fakeProcSpec struct {
	pid     int
	ppid    int
	comm    string
	exe     string
	cmdline []string
	rawStat string
}

func writeFakeProc(t *testing.T, procRoot string, specs ...fakeProcSpec) {
	t.Helper()
	for _, spec := range specs {
		pidDir := filepath.Join(procRoot, strconv.Itoa(spec.pid))
		if err := os.MkdirAll(pidDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", pidDir, err)
		}
		stat := spec.rawStat
		if stat == "" {
			stat = fmt.Sprintf("%d (%s) S %d 1 1 0 -1 0\n", spec.pid, spec.comm, spec.ppid)
		}
		if err := os.WriteFile(filepath.Join(pidDir, "stat"), []byte(stat), 0o644); err != nil {
			t.Fatalf("write stat for pid %d: %v", spec.pid, err)
		}
		if spec.exe != "" {
			if err := os.Symlink(spec.exe, filepath.Join(pidDir, "exe")); err != nil {
				t.Fatalf("symlink exe for pid %d: %v", spec.pid, err)
			}
		}
		if spec.cmdline != nil {
			data := strings.Join(spec.cmdline, "\x00") + "\x00"
			if err := os.WriteFile(filepath.Join(pidDir, "cmdline"), []byte(data), 0o644); err != nil {
				t.Fatalf("write cmdline for pid %d: %v", spec.pid, err)
			}
		}
	}
}

func TestAncestryFrom(t *testing.T) {
	tests := []struct {
		name     string
		startPID int
		specs    []fakeProcSpec
		want     []string
	}{
		{
			name:     "pid 1 returns empty slice",
			startPID: 1,
			want:     nil,
		},
		{
			name:     "pid 0 returns empty slice",
			startPID: 0,
			want:     nil,
		},
		{
			name:     "multi-level ancestry stops at pid 1",
			startPID: 300,
			specs: []fakeProcSpec{
				{pid: 300, ppid: 200, comm: "kde-open", exe: "/usr/bin/kde-open", cmdline: []string{"/usr/bin/kde-open", "https://example.com"}},
				{pid: 200, ppid: 100, comm: "code", exe: "/usr/share/code/code", cmdline: []string{"/usr/share/code/code"}},
				{pid: 100, ppid: 1, comm: "systemd", exe: "/usr/lib/systemd/systemd", cmdline: []string{"/usr/lib/systemd/systemd", "--user"}},
			},
			want: []string{
				"/usr/bin/kde-open", "kde-open",
				"/usr/share/code/code", "code",
				"/usr/lib/systemd/systemd", "systemd",
			},
		},
		{
			name:     "strips deleted suffix from exe symlink",
			startPID: 200,
			specs: []fakeProcSpec{
				{pid: 200, ppid: 1, comm: "code", exe: "/usr/share/code/code (deleted)", cmdline: []string{"/usr/share/code/code"}},
			},
			want: []string{"/usr/share/code/code", "code"},
		},
		{
			name:     "includes comm with spaces and parentheses when exe is present and missing",
			startPID: 200,
			specs: []fakeProcSpec{
				{pid: 200, ppid: 100, comm: "Web Content", exe: "/usr/lib/firefox/firefox"},
				{pid: 100, ppid: 1, comm: "App (Beta)"},
			},
			want: []string{"/usr/lib/firefox/firefox", "firefox", "Web Content", "App (Beta)"},
		},
		{
			name:     "includes argv0 when exe is symlink target",
			startPID: 200,
			specs: []fakeProcSpec{
				{pid: 200, ppid: 1, comm: "app-bin", exe: "/usr/lib/app/app-bin", cmdline: []string{"/usr/bin/my-alias", "--flag"}},
			},
			want: []string{"/usr/lib/app/app-bin", "app-bin", "/usr/bin/my-alias", "my-alias"},
		},
		{
			name:     "python script includes script path and skips url",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "python3.14",
					exe:     "/usr/bin/python3.14",
					cmdline: []string{"/usr/bin/python3.14", "-u", "/usr/local/bin/my-launcher", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/python3.14", "python3.14", "/usr/local/bin/my-launcher", "my-launcher"},
		},
		{
			name:     "python module flag includes module name and skips url",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "python3",
					exe:     "/usr/bin/python3.14",
					cmdline: []string{"python3", "-m", "qutebrowser", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/python3.14", "python3.14", "python3", "qutebrowser"},
		},
		{
			name:     "inline shell command does not leak command or url",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "bash",
					exe:     "/usr/bin/bash",
					cmdline: []string{"bash", "-c", "xdg-open https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/bash", "bash"},
		},
		{
			name:     "login shell strips leading dash from argv0",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "bash",
					exe:     "/usr/bin/bash",
					cmdline: []string{"-bash"},
				},
			},
			want: []string{"/usr/bin/bash", "bash"},
		},
		{
			name:     "system electron app with app.asar includes app directory",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:  200,
					ppid: 1,
					comm: "electron",
					exe:  "/usr/lib/electron34/electron",
					cmdline: []string{
						"/usr/lib/electron34/electron",
						"--ozone-platform=wayland",
						"/usr/lib/obsidian/app.asar",
						"https://example.com/code",
					},
				},
			},
			want: []string{
				"/usr/lib/electron34/electron", "electron",
				"/usr/lib/obsidian/app.asar", "app.asar",
				"/usr/lib/obsidian", "obsidian",
			},
		},
		{
			name:     "system electron app with resources/app.asar strips resources dir",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:  200,
					ppid: 1,
					comm: "electron",
					exe:  "/usr/lib/electron34/electron",
					cmdline: []string{
						"/usr/lib/electron34/electron",
						"/usr/lib/discord/resources/app.asar",
						"https://example.com/code",
					},
				},
			},
			want: []string{
				"/usr/lib/electron34/electron", "electron",
				"/usr/lib/discord/resources/app.asar", "app.asar",
				"/usr/lib/discord", "discord",
			},
		},
		{
			name:     "setproctitle argv0 with whitespace keeps first token without colon",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "worker",
					exe:     "/usr/bin/worker",
					cmdline: []string{"my-app: running job https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/worker", "worker", "my-app"},
		},
		{
			name:     "missing upper ancestor returns partial ancestry gracefully",
			startPID: 200,
			specs: []fakeProcSpec{
				{pid: 200, ppid: 999, comm: "code", exe: "/usr/share/code/code"},
			},
			want: []string{"/usr/share/code/code", "code"},
		},
		{
			name:     "stdin marker stops extraction",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "python3",
					exe:     "/usr/bin/python3.14",
					cmdline: []string{"python3", "-", "file:/tmp/code"},
				},
			},
			want: []string{"/usr/bin/python3.14", "python3.14", "python3"},
		},
		{
			name:     "attached python inline code flag stops extraction",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "python3",
					exe:     "/usr/bin/python3.14",
					cmdline: []string{"python3", "-cimport sys; print(sys.argv)", "/tmp/code"},
				},
			},
			want: []string{"/usr/bin/python3.14", "python3.14", "python3"},
		},
		{
			name:     "node eval with equals stops extraction",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "node",
					exe:     "/usr/bin/node",
					cmdline: []string{"node", "--eval=console.log(1)", "/tmp/code"},
				},
			},
			want: []string{"/usr/bin/node", "node"},
		},
		{
			name:     "perl combined inline code flag stops extraction",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "perl",
					exe:     "/usr/bin/perl",
					cmdline: []string{"perl", "-pe", "s/a/b/", "/tmp/code"},
				},
			},
			want: []string{"/usr/bin/perl", "perl"},
		},
		{
			name:     "node skips require operand before script",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "node",
					exe:     "/usr/bin/node",
					cmdline: []string{"node", "--require", "/opt/preload.js", "/opt/launcher.js", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/node", "node", "/opt/launcher.js", "launcher.js"},
		},
		{
			name:     "python skips W and X option operands before script",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "python3",
					exe:     "/usr/bin/python3.14",
					cmdline: []string{"python3", "-W", "ignore", "-X", "dev", "/opt/launcher.py", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/python3.14", "python3.14", "python3", "/opt/launcher.py", "launcher.py"},
		},
		{
			name:     "perl skips I operand and ignores e inside M module name",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "perl",
					exe:     "/usr/bin/perl",
					cmdline: []string{"perl", "-I", "/opt/lib", "-MData::Dumper", "/opt/launcher.pl"},
				},
			},
			want: []string{"/usr/bin/perl", "perl", "/opt/launcher.pl", "launcher.pl"},
		},
		{
			name:     "bash skips combined option o operand before script",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "bash",
					exe:     "/usr/bin/bash",
					cmdline: []string{"bash", "-euo", "pipefail", "/opt/launcher.sh"},
				},
			},
			want: []string{"/usr/bin/bash", "bash", "/opt/launcher.sh", "launcher.sh"},
		},
		{
			name:     "deno run extracts script after config option and subcommand",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "deno",
					exe:     "/usr/bin/deno",
					cmdline: []string{"deno", "-c", "deno.json", "run", "--allow-net", "/opt/launcher.ts", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/deno", "deno", "/opt/launcher.ts", "launcher.ts"},
		},
		{
			name:     "deno eval stops extraction",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "deno",
					exe:     "/usr/bin/deno",
					cmdline: []string{"deno", "eval", "Deno.exit(0)", "/tmp/code"},
				},
			},
			want: []string{"/usr/bin/deno", "deno"},
		},
		{
			name:     "bun run skips cwd operand and extracts bare script filename",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "bun",
					exe:     "/usr/bin/bun",
					cmdline: []string{"bun", "run", "--cwd", "/opt/app", "launcher.ts", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/bun", "bun", "launcher.ts"},
		},
		{
			name:     "python accepts relative bare script filename",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "python3",
					exe:     "/usr/bin/python3.14",
					cmdline: []string{"python3", "launcher.py", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/python3.14", "python3.14", "python3", "launcher.py"},
		},
		{
			name:     "node accepts relative bare script filename",
			startPID: 200,
			specs: []fakeProcSpec{
				{
					pid:     200,
					ppid:    1,
					comm:    "node",
					exe:     "/usr/bin/node",
					cmdline: []string{"node", "launcher.js", "https://example.com/code"},
				},
			},
			want: []string{"/usr/bin/node", "node", "launcher.js"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			procRoot := t.TempDir()
			writeFakeProc(t, procRoot, tt.specs...)
			got, err := ancestryFrom(tt.startPID, procRoot)
			if err != nil {
				t.Fatalf("ancestryFrom() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ancestryFrom() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestAncestryFromErrors(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T) (int, string)
		wantErr string
	}{
		{
			name: "non-existent procRoot returns error",
			setup: func(t *testing.T) (int, string) {
				return 200, filepath.Join(t.TempDir(), "does-not-exist")
			},
			wantErr: "read ",
		},
		{
			name: "cycle detection returns error",
			setup: func(t *testing.T) (int, string) {
				procRoot := t.TempDir()
				writeFakeProc(t, procRoot,
					fakeProcSpec{pid: 200, ppid: 100, comm: "a"},
					fakeProcSpec{pid: 100, ppid: 200, comm: "b"},
				)
				return 200, procRoot
			},
			wantErr: "cycle detected in process ancestry at pid 200",
		},
		{
			name: "malformed stat returns parse error",
			setup: func(t *testing.T) (int, string) {
				procRoot := t.TempDir()
				writeFakeProc(t, procRoot,
					fakeProcSpec{pid: 200, rawStat: "invalid-stat-line"},
				)
				return 200, procRoot
			},
			wantErr: "invalid stat format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pid, procRoot := tt.setup(t)
			_, err := ancestryFrom(pid, procRoot)
			if err == nil {
				t.Fatalf("ancestryFrom() error = nil, want containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ancestryFrom() error = %q, want containing %q", err.Error(), tt.wantErr)
			}
		})
	}
}
