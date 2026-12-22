package launcher

import (
	"reflect"
	"testing"
)

func TestSplitPrefix(t *testing.T) {
	const game = `C:\Games\OoT\hookshot.exe`
	for prefix, want := range map[string][2][]string{
		"":                                      {nil, {game}},
		"DXVK_HUD=1":                            {{"DXVK_HUD=1"}, {game}},
		`A=1 B="x y" wrap.exe --fast`:           {{"A=1", "B=x y"}, {"wrap.exe", "--fast", game}},
		`"C:\Program Files\w.exe" %command% -x`: {nil, {`C:\Program Files\w.exe`, game, "-x"}},
	} {
		env, args, err := SplitPrefix(game, prefix)
		if err != nil || !reflect.DeepEqual(env, want[0]) || !reflect.DeepEqual(args, want[1]) {
			t.Errorf("%q: %q %q %v", prefix, env, args, err)
		}
	}
	for _, bad := range []string{`"open`, "a\nb"} {
		if _, _, err := SplitPrefix(game, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
