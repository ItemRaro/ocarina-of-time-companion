//go:build windows

package launcher

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const createNewProcessGroup = 0x00000200

func ownGroup() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
}

// isProgram: an .exe.
func isProgram(name string, _ fs.FileMode) bool {
	return strings.HasSuffix(strings.ToLower(name), ".exe")
}

func notProgram(path string) error { return fmt.Errorf("%s isn't a program (.exe)", path) }

// GameCommand: how the game is started. prefix goes in front of the program:
// variables first ("DXVK_HUD=1"), then a wrapper and its options (see
// SplitPrefix).
func GameCommand(program, prefix string) (*exec.Cmd, error) {
	env, args, err := SplitPrefix(program, prefix)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(args[0], args[1:]...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd, nil
}
