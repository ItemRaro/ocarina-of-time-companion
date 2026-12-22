//go:build linux

package launcher

import (
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"syscall"
)

func ownGroup() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// isProgram: an executable file; the game (no extension) or an AppImage.
func isProgram(name string, mode fs.FileMode) bool {
	base := name[strings.LastIndexByte(name, '/')+1:]
	if strings.Contains(base, ".") && !strings.HasSuffix(strings.ToLower(base), ".appimage") {
		return false
	}
	return mode&0o111 != 0
}

func notProgram(path string) error { return fmt.Errorf("%s isn't executable (chmod +x it)", path) }

// GameCommand: how the game is started. prefix goes in front of the program,
// like a Steam launch option: wrappers and variables ("game-performance",
// "gamemoderun mangohud", "DXVK_HUD=1 game-performance"), shell-parsed, with
// %command% standing for the program when it isn't at the end.
func GameCommand(program, prefix string) (*exec.Cmd, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return exec.Command(program), nil
	}
	if strings.ContainsAny(prefix, "\n\r") {
		return nil, errors.New("the launch prefix must be one line")
	}
	line := prefix + ` "$@"`
	if strings.Contains(prefix, "%command%") {
		line = strings.ReplaceAll(prefix, "%command%", `"$@"`)
	}
	// env runs the first word (a variable is set, a wrapper is started), and
	// exec keeps the game a descendant without an extra shell around it.
	script := "exec env " + line
	if err := exec.Command("/bin/sh", "-n", "-c", script).Run(); err != nil {
		return nil, fmt.Errorf("the launch prefix isn't valid shell: %s", prefix)
	}
	return exec.Command("/bin/sh", "-c", script, "oot-game", program), nil
}
