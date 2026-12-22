package main

// Starts the game as a child of the companion, so the companion may read its
// memory (Yama ptrace_scope 1 only allows that for descendants). The game is
// put in its own process group: stopping the companion doesn't stop the game.

import (
	"errors"
	"fmt"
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

func (l *Launcher) Launch(gamePath string) error {
	program, err := ResolveGame(gamePath)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cmd != nil {
		return errors.New("the game is already running")
	}
	cmd := exec.Command(program)
	cmd.Dir = filepath.Dir(program)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if l.logPath != "" {
		if f, err := os.OpenFile(l.logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
			cmd.Stdout, cmd.Stderr = f, f
			defer f.Close() // the child keeps its own copy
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
