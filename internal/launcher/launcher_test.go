//go:build linux

package launcher

import (
	"os"
	"path/filepath"
	"testing"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

func TestResolveGame(t *testing.T) {
	dir := t.TempDir()
	if _, err := ResolveGame(dir); err == nil {
		t.Fatal("empty folder resolved")
	}
	testutil.Must(t, os.WriteFile(filepath.Join(dir, "hookshot_log.txt"), nil, 0o644))
	testutil.Must(t, os.WriteFile(filepath.Join(dir, "Hookshot-v3.0.2-x86_64.AppImage"), nil, 0o755))
	testutil.Must(t, os.WriteFile(filepath.Join(dir, "hookshot"), nil, 0o755))
	if p, err := ResolveGame(dir); err != nil || filepath.Base(p) != "hookshot" {
		t.Fatalf("resolved %q, %v", p, err)
	}
	testutil.Must(t, os.WriteFile(filepath.Join(dir, "notexec"), nil, 0o644))
	if _, err := ResolveGame(filepath.Join(dir, "notexec")); err == nil {
		t.Fatal("a non-executable file resolved")
	}
}

func TestGameCommand(t *testing.T) {
	dir := t.TempDir()
	game := filepath.Join(dir, "hookshot")
	testutil.Must(t, os.WriteFile(game, []byte("#!/bin/sh\necho \"$GREETING $*\"\n"), 0o755))
	wrapper := filepath.Join(dir, "wrap")
	testutil.Must(t, os.WriteFile(wrapper, []byte("#!/bin/sh\nexport GREETING=wrapped\nexec \"$@\" --from-wrapper\n"), 0o755))
	for prefix, want := range map[string]string{
		"":                                      " ",
		"GREETING=hi":                           "hi ",
		wrapper:                                 "wrapped --from-wrapper",
		"GREETING=x " + wrapper:                 "wrapped --from-wrapper",
		"GREETING='a b' %command% --fullscreen": "a b --fullscreen",
	} {
		cmd, err := GameCommand(game, prefix)
		if err != nil {
			t.Fatalf("%q: %v", prefix, err)
		}
		out, err := cmd.Output()
		if err != nil || string(out) != want+"\n" {
			t.Errorf("%q: got %q (%v), want %q", prefix, out, err, want)
		}
	}
	for _, bad := range []string{"'unclosed", "a\nb"} {
		if _, err := GameCommand(game, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
