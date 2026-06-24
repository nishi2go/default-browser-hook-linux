package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nishi2go/default-browser-hook-linux/internal/config"
	"github.com/nishi2go/default-browser-hook-linux/internal/launcher"
	"github.com/nishi2go/default-browser-hook-linux/internal/process"
	"github.com/nishi2go/default-browser-hook-linux/internal/router"
)

func Run(args []string, o, e io.Writer) error {
	if len(args) < 2 {
		usage(e, args[0])
		return fmt.Errorf("missing URL")
	}
	return runOpen(args[0], args[1:], o, e, process.NewLinuxProc(), launcher.NewCommandLauncher())
}

func runOpen(program string, args []string, o, e io.Writer, ancestry process.AncestryProvider, starter launcher.Launcher) error {
	flags := flag.NewFlagSet(program, flag.ContinueOnError)
	flags.SetOutput(e)
	configPath := flags.String("config", "", "path to TOML config")
	dryRun := flags.Bool("dry-run", false, "print route without launching")
	verbose := flags.Bool("verbose", false, "print debug details with dry-run")

	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		openUsage(e, program)
		return fmt.Errorf("requires exactly one URL argument")
	}
	url := flags.Arg(0)
	if url == "" {
		return fmt.Errorf("URL must not be empty")
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	callers, err := ancestry.Ancestry()
	if err != nil {
		return err
	}
	rt, err := router.New(*cfg)
	if err != nil {
		return err
	}
	result, err := rt.Match(url, callers, cfg.Browsers)
	if err != nil {
		return err
	}
	if *dryRun {
		fmt.Fprintf(o, "rule=%s browser=%s argv=%s\n", result.Rule, result.Browser, formatArgv(result.Command))
		if *verbose {
			fmt.Fprintf(o, "ancestry=%s\n", formatArgv(callers))
		}
		return nil
	}
	return starter.Launch(result.Command, o, e)
}

func usage(w io.Writer, program string) {
	fmt.Fprintf(w, "Usage:\n")
	openUsage(w, program)
}

func openUsage(w io.Writer, program string) {
	fmt.Fprintf(w, "  %s [-config path] [-dry-run] [-verbose] URL\n", program)
}

func formatArgv(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = fmt.Sprintf("%q", arg)
	}
	return strings.Join(quoted, " ")
}
