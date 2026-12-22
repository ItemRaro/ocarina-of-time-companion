package launcher

import (
	"errors"
	"strings"
)

// SplitPrefix: a launch prefix without a shell (Windows): the leading
// NAME=value words are variables, the rest a wrapper and its options, split
// on spaces (double quotes keep spaces in); %command% stands for the program
// when it isn't at the end. Returns the variables and the command line.
func SplitPrefix(program, prefix string) (env, args []string, err error) {
	words, err := splitWords(strings.TrimSpace(prefix))
	if err != nil {
		return nil, nil, err
	}
	for len(words) > 0 && strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "=") {
		env = append(env, words[0])
		words = words[1:]
	}
	if i := indexOf(words, "%command%"); i >= 0 {
		args = append(append(append([]string{}, words[:i]...), program), words[i+1:]...)
	} else {
		args = append(words, program)
	}
	return env, args, nil
}
func indexOf(s []string, w string) int {
	for i, x := range s {
		if x == w {
			return i
		}
	}
	return -1
}

func splitWords(s string) ([]string, error) {
	if strings.ContainsAny(s, "\n\r") {
		return nil, errors.New("the launch prefix must be one line")
	}
	var out []string
	var cur strings.Builder
	in, quoted := false, false
	for _, r := range s {
		switch {
		case r == '"':
			quoted, in = !quoted, true
		case r == ' ' && !quoted:
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if quoted {
		return nil, errors.New("the launch prefix has an unclosed quote")
	}
	if in {
		out = append(out, cur.String())
	}
	return out, nil
}
