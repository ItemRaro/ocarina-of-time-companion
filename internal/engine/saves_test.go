package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
)

// A save folder typed in the settings the way people write it: with "~",
// and Hookshot's save root instead of the <user id> folder inside it.
func TestResolveSaveDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, ".local", "share", "hookshot", "save")
	old := filepath.Join(root, "0000000000000000000000000000000a")
	user := filepath.Join(root, "5a3c9e1f0b7d24680000000000000001")
	for i, dir := range []string{old, user} {
		slot := filepath.Join(dir, "slot_01")
		testutil.Must(t, os.MkdirAll(slot, 0o755))
		sav := filepath.Join(slot, "progress.sav")
		testutil.Must(t, os.WriteFile(sav, testutil.CheckedSave().Encode(), 0o644))
		at := time.Now().Add(time.Duration(i-2) * time.Hour)
		testutil.Must(t, os.Chtimes(sav, at, at))
	}
	t.Setenv("SAVES", root)
	for in, want := range map[string]string{
		"~/.local/share/hookshot/save":  user, // the root: the user folder saved last
		"~/.local/share/hookshot/save/": user,
		"$SAVES":                        user,
		user:                            user, // already the right folder
		"~/.local/share/hookshot/save/0000000000000000000000000000000a": old,
		" " + user + " ":               user,
		filepath.Join(home, "nothing"): filepath.Join(home, "nothing"),
	} {
		if got := ResolveSaveDir(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
	if !HasSaves(user) || HasSaves(root) {
		t.Error("HasSaves")
	}
}
