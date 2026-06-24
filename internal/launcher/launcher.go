package launcher

import (
	"fmt"
	"io"
	"os/exec"
)

type Launcher interface {
	Launch(argv []string, o, e io.Writer) error
}

type commandLauncher struct{}

func NewCommandLauncher() Launcher {
	return commandLauncher{}
}

func (commandLauncher) Launch(argv []string, o, e io.Writer) error {
	if len(argv) == 0 || argv[0] == "" {
		return fmt.Errorf("browser command must not be empty")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout = o
	cmd.Stderr = e
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %q: %w", argv[0], err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("release %q: %w", argv[0], err)
	}
	return nil
}
