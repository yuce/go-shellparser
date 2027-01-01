package shellparser_test

import (
	"fmt"
	"math/rand"
	"os/exec"
	"strings"
	"testing"

	"github.com/yuce/go-shellparser"
)

// bashArgs runs in through bash exactly as a command string would be split by
// a shell: the input is interpolated unquoted into `set -- <input>`, so bash
// performs its own word splitting, globbing and expansion on it — the same
// treatment a real command line would get. The resulting arguments are
// delivered NUL-separated so that no value is distorted by the test harness.
func bashArgs(t *testing.T, input string) []string {
	t.Helper()
	cmd := exec.Command("bash", "-c", "set -- "+input+"; while [ $# -gt 0 ]; do printf '%s\\0' \"$1\"; shift; done")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash %q failed: %v", input, err)
	}
	s := string(out)
	if s == "" {
		return []string{} // zero arguments
	}
	// Every token is emitted as exactly one NUL-terminated string, so the
	// output always ends with a NUL when there is at least one argument.
	return strings.Split(strings.TrimSuffix(s, "\x00"), "\x00")
}

// TestParseAgainstRealShell compares Parse's output with what real bash
// produces for the same command string.
//
// Inputs that are syntactically incomplete for bash on their own (a lone
// trailing backslash, an unbalanced quote) cannot be compared this way; those
// cases are covered by the unit tests in shellparse_test.go.
func TestParseAgainstRealShell(t *testing.T) {
	inputs := []string{
		`"a\nb"`, `"a\tb"`, `"a\vb"`, `"a\rb"`, `"a\zb"`, `"a\$b"`, "\"a\\`b\"",
		`"a\"b"`, `"a\\b"`, `"a\!b"`, "\"a\\\nb\"",
		"a\\\nb", `""`, `''`, `"" ''`, `cmd "" x`,
		"echo hello\\\nworld", `a  b`, `'a b' "c d"`,
		`café "世界"`, `"héllo \"abc\""`,
	}
	for _, in := range inputs {
		want, err := shellparser.Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", in, err)
		}
		got := bashArgs(t, in)
		if len(got) != len(want) {
			t.Errorf("Parse(%q): parser=%q bash=%q", in, want, got)
			continue
		}
		for i := range want {
			if want[i] != got[i] {
				t.Errorf("Parse(%q): arg[%d] parser=%q bash=%q", in, i, want[i], got[i])
			}
		}
	}
}

// TestEscapeRoundTripAgainstRealShell checks the full round trip through a
// real shell: Escape(s) is interpolated (unquoted) into `set -- <escaped>`,
// so bash must perform its own word splitting/globbing/expansion on it and
// hand the original string s back as exactly one argument, NUL-separated.
// This exercises Escape's quoting against actual shell behaviour rather than
// only against the parser (issue 11: round-trip coverage, mechanically).
func TestEscapeRoundTripAgainstRealShell(t *testing.T) {
	inputs := []string{
		"", "hello", "hello world", "  leading and trailing  ",
		"*", "$HOME", "$(echo pwned)", "`id`",
		"a;b", "a|b", "a&b", ">file", "(paren)", "{brace}", "[bracket]", "#hash", "!bang", "~user",
		`quote"dquote`, "single'quote", `both'"quotes`, `back\slash`,
		"new\nline", "tab\tchar", "'; rm -rf /; '", "\\\n",
		"café", "世界", "-rf", "--",
	}

	for _, in := range inputs {
		escaped, err := shellparser.Escape(in)
		if err != nil {
			t.Fatalf("Escape(%q): unexpected error: %v", in, err)
		}
		// bash splits the escaped token itself; whatever comes back as
		// $1 must be the original input.
		got := bashArgs(t, escaped)
		if len(got) != 1 || got[0] != in {
			t.Errorf("Escape(%q) = %q: bash round-trip got %q, want [%q]", in, escaped, got, in)
		}
	}
}

// TestParseDeterministic verifies that Parse is deterministic: repeated calls
// on the same input return equal results (guards against accidental reliance
// on map iteration or shared mutable state).
func TestParseDeterministic(t *testing.T) {
	inputs := []string{
		`echo 'single' "double"`, "a\\\nb", `"" ''`, "ls\ncmd", "cmd \\xff",
		`"héllo \"abc\""`,
	}
	for _, in := range inputs {
		first, err := shellparser.Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", in, err)
		}
		for i := 0; i < 10; i++ {
			got, err := shellparser.Parse(in)
			if err != nil {
				t.Fatalf("Parse(%q) error on repeat: %v", in, err)
			}
			if fmt.Sprint(first) != fmt.Sprint(got) {
				t.Fatalf("Parse(%q) is nondeterministic: first=%q got=%q", in, first, got)
			}
		}
	}
}

// TestFuzzParseAgainstBash is a pseudo-fuzz test (issue 11): it generates
// random strings from an alphabet of characters the parser and bash interpret
// identically — alphanumerics, whitespace, quotes, backslash — and compares
// Parse's split with bash's own word splitting via `set --`.
//
// The alphabet deliberately excludes shell metacharacters like ;, |, $ and *:
// bash treats those as syntax (operators, expansion, globbing) while the
// parser intentionally treats them as literal characters, so comparing them
// differentially would only produce expected, documented divergences.
//
// Inputs ending in a bare backslash are skipped: the harness appends a
// script suffix after the input, which such a backslash would escape.
// Skipped entirely when bash is unavailable.
func TestFuzzParseAgainstBash(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}

	alphabet := []rune("abc xyz '\"\\\t")

	const rounds = 300
	rng := rand.New(rand.NewSource(1)) // fixed seed: reproducible on failure
	for i := 0; i < rounds; i++ {
		n := 1 + rng.Intn(12)
		var sb strings.Builder
		for j := 0; j < n; j++ {
			sb.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		input := sb.String()
		if strings.HasSuffix(input, `\`) {
			continue // would escape the harness's script suffix
		}

		got, perr := shellparser.Parse(input)

		// Determine whether bash accepts the input as-is. A syntax error
		// (typically an unclosed quote) means the input is incomplete; both
		// sides are then simply checked for disagreement in acceptance.
		check := exec.Command("bash", "-c", "set -- "+input)
		berr := check.Run()

		if berr != nil {
			// bash rejected the input (unclosed quote / incomplete syntax).
			// The parser must not have silently accepted it.
			if perr == nil {
				t.Errorf("Parse(%q): bash rejected the input but parser returned %q", input, got)
			}
			continue
		}
		if perr != nil {
			t.Errorf("Parse(%q): unexpected parser error: %v (bash accepted the input)", input, perr)
			continue
		}

		want := bashArgs(t, input)
		if len(want) != len(got) {
			t.Errorf("Parse(%q): parser=%q bash=%q", input, got, want)
			continue
		}
		for j := range want {
			if want[j] != got[j] {
				t.Errorf("Parse(%q): arg[%d] parser=%q bash=%q", input, j, got[j], want[j])
			}
		}
	}
}

// TestFuzzEscapeRoundTripAgainstBash is the companion fuzz test for Escape:
// random strings (including tricky combinations of quotes, backslashes and
// shell metacharacters) must survive Escape + real bash splitting unchanged.
// Escape's output is always well-formed for the shell, so every generated
// input is comparable — no metacharacter restrictions are needed here.
func TestFuzzEscapeRoundTripAgainstBash(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}

	alphabet := []rune(`abc "';\|&><()*?!~$` + "\n\t")

	const rounds = 300
	rng := rand.New(rand.NewSource(2)) // fixed seed: reproducible on failure
	for i := 0; i < rounds; i++ {
		n := 1 + rng.Intn(16)
		var sb strings.Builder
		for j := 0; j < n; j++ {
			sb.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		in := sb.String()

		escaped, err := shellparser.Escape(in)
		if err != nil {
			t.Fatalf("Escape(%q): unexpected error: %v", in, err)
		}
		// bash splits the escaped token itself (unquoted interpolation into
		// `set -- <escaped>`); $1 must come back as the original input.
		got := bashArgs(t, escaped)
		if len(got) != 1 || got[0] != in {
			t.Errorf("Escape(%q) = %q: bash round-trip got %q, want [%q]", in, escaped, got, in)
		}
	}
}

// TestErrorPositionsRuneConsistent verifies that unclosed-quote errors report
// positions consistently for input containing multi-byte runes (issue 7):
// the reported range is expressed in runes of the input, and the end
// position equals the total rune count of the input.
func TestErrorPositionsRuneConsistent(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		wantIn int // rune offset of the opening quote
	}{
		{name: "ascii", input: `'unclosed`, wantIn: 0},
		{name: "multibyte before single quote", input: `héllo 'abc`, wantIn: 6},
		{name: "multibyte before double quote", input: `世界 "abc`, wantIn: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := shellparser.Parse(tt.input)
			if err == nil {
				t.Fatalf("expected error for %q", tt.input)
			}
			// Extract "position a-b" from the message and check the end
			// equals the input's rune count.
			var start, end int
			if _, scanErr := fmt.Sscanf(err.Error(), "unclosed quote at position %d-%d", &start, &end); scanErr != nil {
				t.Fatalf("unexpected error format: %v", err)
			}
			if start != tt.wantIn {
				t.Errorf("Parse(%q): start position = %d, want %d (%v)", tt.input, start, tt.wantIn, err)
			}
			if end != len([]rune(tt.input)) {
				t.Errorf("Parse(%q): end position = %d, want %d (rune count) (%v)", tt.input, end, len([]rune(tt.input)), err)
			}
		})
	}
}
