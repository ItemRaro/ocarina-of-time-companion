// Package launcher finds and starts the game (with an optional launch
// prefix) as a child of the companion, so its memory can be read.
package launcher

// Starts the game as a child of the companion, so the companion may read its
// memory (on Linux, Yama ptrace_scope 1 only allows that for descendants).
// The game gets its own process group: stopping the companion doesn't stop
// the game.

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

var (
	gameNamePattern = regexp.MustCompile(`(?i)^(hookshot|longshot)`)
	builderPattern  = regexp.MustCompile(`(?i)builder`) // HookshotBuilder.exe makes the game, it isn't it
)

// gameRank: 0 for the game itself (hookshot, hookshot.exe), 1 otherwise.
func gameRank(name string) int {
	n := strings.ToLower(strings.TrimSuffix(strings.ToLower(name), ".exe"))
	if n == "hookshot" || n == "longshot" {
		return 0
	}
	return 1
}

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
		if !isProgram(path, st.Mode()) {
			return "", notProgram(path)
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
		if e.IsDir() || !gameNamePattern.MatchString(n) || builderPattern.MatchString(n) {
			continue
		}
		if info, err := e.Info(); err == nil && isProgram(n, info.Mode()) {
			found = append(found, n)
		}
	}
	if len(found) == 0 {
		return "", fmt.Errorf("no hookshot/longshot program in %s", path)
	}
	// The built game (hookshot, hookshot.exe) before anything else that
	// matches (an AppImage of the builder)
	sort.SliceStable(found, func(i, j int) bool { return gameRank(found[i]) < gameRank(found[j]) })
	return filepath.Join(path, found[0]), nil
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
	cmd.SysProcAttr = ownGroup()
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
