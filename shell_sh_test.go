package shellparser_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/yuce/go-shellparser"
)

// TestEscapeAgainstRealShell feeds the escaped strings to /bin/sh through
// `printf '%s\n' <args>` and checks that each one arrives as exactly one
// argument with its original value. Skipped if no POSIX shell is available.
func TestEscapeAgainstRealShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no POSIX shell available")
	}

	inputs := []string{
		"hello",
		"hello world",
		"*",
		"$HOME",
		"$(echo pwned)",
		"`id`",
		"a;b",
		"a|b",
		">out",
		"it's",
		"'",
		"''",
		"'; rm -rf /; '",
		"café 世界",
		"-rf",
		"a\tb",
	}

	escaped := make([]string, len(inputs))
	for i, in := range inputs {
		e, err := shellparser.Escape(in)
		if err != nil {
			t.Fatalf("Escape(%q): unexpected error: %v", in, err)
		}
		escaped[i] = e
	}

	cmd := exec.Command(sh, "-c", "printf '[%s]\\n' "+strings.Join(escaped, " "))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("running sh: %v", err)
	}

	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(inputs) {
		t.Fatalf("expected %d lines, got %d: %q", len(inputs), len(lines), string(out))
	}
	for i, line := range lines {
		want := "[" + inputs[i] + "]"
		if line != want {
			t.Errorf("line %d: expected %q, got %q", i, want, line)
		}
	}
}
