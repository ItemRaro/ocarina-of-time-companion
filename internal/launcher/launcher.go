// Package launcher finds and starts the game (with an optional launch
// prefix) as a child of the companion, so its memory can be read.
package launcher

// Starts the game as a child of the companion, so the companion may read its
// memory (Yama ptrace_scope 1 only allows that for descendants). The game is
// put in its own process group: stopping the companion doesn't stop the game.

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// New: a launcher writing the game's output to logPath ("" = discard).
func New(logPath string) *Launcher { return &Launcher{logPath: logPath} }

type Launcher struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	exited  string
	logPath string
}

var gameNamePattern = regexp.MustCompile(`(?i)^(hookshot|longshot)`)

// ResolveGame: the program to start. path may be the program itself (the
// game binary or its AppImage) or the folder it is in.
func ResolveGame(path string) (string, error) {
	if path == "" {
		return "", errors.New("no game set: point the companion at Hookshot's game folder or binary")
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		if st.Mode()&0o111 == 0 {
			return "", fmt.Errorf("%s isn't executable (chmod +x it)", path)
		}
		return path, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return "", err
	}
	var found []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !gameNamePattern.MatchString(n) || strings.Contains(n, ".") && !strings.HasSuffix(strings.ToLower(n), ".appimage") {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode()&0o111 != 0 {
			found = append(found, n)
		}
	}
	if len(found) == 0 {
		return "", fmt.Errorf("no hookshot/longshot program in %s", path)
	}
	// The built game (no extension) before an AppImage of the builder
	sort.Slice(found, func(i, j int) bool { return !strings.Contains(found[i], ".") && strings.Contains(found[j], ".") })
	return filepath.Join(path, found[0]), nil
}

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

func (l *Launcher) Launch(gamePath, prefix string) error {
	program, err := ResolveGame(gamePath)
	if err != nil {
		return err
	}
	cmd, err := GameCommand(program, prefix)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cmd != nil {
		return errors.New("the game is already running")
	}
	cmd.Dir = filepath.Dir(program)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if l.logPath != "" {
		if f, err := os.OpenFile(l.logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
			cmd.Stdout, cmd.Stderr = f, f
			if _, err := fmt.Fprintf(f, "oot-companion: starting %q\n", cmd.Args); err != nil {
				log.Printf("game log: %v", err)
			}
			defer func() { // the child keeps its own copy
				if err := f.Close(); err != nil {
					log.Printf("game log: %v", err)
				}
			}()
		}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	l.cmd, l.exited = cmd, ""
	go func() {
		err := cmd.Wait()
		l.mu.Lock()
		defer l.mu.Unlock()
		l.cmd = nil
		l.exited = "The game closed"
		if err != nil {
			l.exited += " (" + err.Error() + ")"
		}
		l.exited += " at " + time.Now().Format("15:04:05") + "."
	}()
	return nil
}

// Running: the launched process, 0 if none, and why the last one ended.
func (l *Launcher) Running() (int, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cmd == nil || l.cmd.Process == nil {
		return 0, l.exited
	}
	return l.cmd.Process.Pid, ""
}
