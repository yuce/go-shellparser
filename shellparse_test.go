package shellparser_test

import (
	"errors"
	"testing"

	"github.com/yuce/go-shellparser"
)

func TestSimpleArguments(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "simple arguments",
			input:    "ls -la /tmp",
			expected: []string{"ls", "-la", "/tmp"},
		},
		{
			name:     "single argument",
			input:    "hello",
			expected: []string{"hello"},
		},
		{
			name:     "multiple spaces",
			input:    "echo   hello",
			expected: []string{"echo", "hello"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d args, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

func TestSingleQuotes(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "single quotes preserve space",
			input:    "'hello world'",
			expected: []string{"hello world"},
		},
		{
			name:     "concatenated single quotes",
			input:    "'hello''world'",
			expected: []string{"helloworld"},
		},
		// In single quotes, backslash has no special meaning
		// So \' is literally a backslash followed by ' which ends the quote
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d args, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

func TestDoubleQuotes(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "double quotes with newline escape",
			input:    "\"hello\\nworld\"",
			expected: []string{"hello\\nworld"},
		},
		{
			name:     "double quotes with tab escape",
			input:    "\"hello\\tworld\"",
			expected: []string{"hello\\tworld"},
		},
		{
			name:     "double quotes with carriage return",
			input:    "\"hello\\rworld\"",
			expected: []string{"hello\\rworld"},
		},
		{
			name:     "double quotes with escaped double quote",
			input:    "\"say \\\"hi\\\"\"",
			expected: []string{"say \"hi\""},
		},
		{
			name:     "double quotes with escaped single quote",
			input:    "\"don't\"",
			expected: []string{"don't"},
		},
		{
			name:     "double quotes with escaped backslash",
			input:    "\"path\\\\to\\\\file\"",
			expected: []string{"path\\to\\file"},
		},
		{
			name:     "double quotes with backspace",
			input:    "\"hello\\bworld\"",
			expected: []string{"hello\\bworld"},
		},
		{
			name:     "double quotes with form feed",
			input:    "\"hello\\fworld\"",
			expected: []string{"hello\\fworld"},
		},
		// Vertical tab character (VT = 0x0B = 11 decimal)
		{
			name:     "double quotes with vertical tab",
			input:    "\"hello\\vworld\"",
			expected: []string{"hello" + "\\v" + "world"},
		},
		{
			name:     "backslash before dollar is literal",
			input:    "\"a\\$b\"",
			expected: []string{"a$b"},
		},
		{
			name:     "backslash before backtick is literal",
			input:    "\"a\\`b\"",
			expected: []string{"a`b"},
		},
		{
			name:     "backslash before exclamation is literal",
			input:    "\"a\\!b\"",
			expected: []string{"a\\!b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d args, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

func TestMixedQuotes(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "mixed quotes",
			input:    `echo 'single' "double"`,
			expected: []string{"echo", "single", "double"},
		},
		{
			name:     "nested style single then double",
			input:    `'first' "second" third`,
			expected: []string{"first", "second", "third"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d args, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

func TestLineContinuation(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "line continuation with backslash newline - no space after",
			input:    "echo hello\\\nworld",
			expected: []string{"echo", "helloworld"},
		},
		{
			name:     "multiple line continuations",
			input:    "hello\\\nworld\\\ntest",
			expected: []string{"helloworldtest"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d args, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

func TestUnclosedQuotes(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "unclosed single quote",
			input: "'unclosed",
		},
		{
			name:  "unclosed double quote",
			input: "\"unclosed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err == nil {
				t.Fatalf("expected error for %s, got result: %v", tt.name, result)
			}
		})
	}
}

func TestDoubleQuoteLineContinuation(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "backslash before newline inside double quotes is a continuation",
			input: "\"hello\\\nworld\"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			expected := []string{"helloworld"}
			if len(result) != len(expected) {
				t.Errorf("expected %d args, got %d: %v", len(expected), len(result), result)
				return
			}
			for i, arg := range result {
				if arg != expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, expected[i], arg)
				}
			}
		})
	}
}

func TestEmptyInput(t *testing.T) {
	result, err := shellparser.Parse("")
	if err != nil {
		t.Fatalf("unexpected error on empty input: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("expected empty slice or nil, got: %v", result)
	}
}

func TestBackslashEscapingOutsideQuotes(t *testing.T) {
	result, err := shellparser.Parse("echo \\*")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := []string{"echo", "*"}
	if len(result) != len(expected) {
		t.Errorf("expected %d args, got %d: %v", len(expected), len(result), result)
	}
	for i, arg := range result {
		if arg != expected[i] {
			t.Errorf("arg[%d]: expected %q, got %q", i, expected[i], arg)
		}
	}
}

// Additional edge case tests
func TestEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "quoted argument with internal spaces preserved",
			input:    `"a b" c`,
			expected: []string{"a b", "c"},
		},
		{
			name:     "backslash at end outside quotes",
			input:    `test\`,
			expected: []string{"test"},
		},
		{
			name:     "multiple consecutive backslashes - each escapes the next",
			input:    `\\\`,
			expected: []string{"\\"}, // First \ escapes second = one literal \, trailing \ at EOL is dropped
		},
		{
			name:     "unicode characters",
			input:    `hello 世界`,
			expected: []string{"hello", "世界"},
		},
		{
			name:     "quote followed by unquoted text (no separator)",
			input:    `'single'world`,
			expected: []string{"singleworld"},
		},
		{
			name:     "empty quoted strings produce empty arguments",
			input:    `"" ''`,
			expected: []string{"", ""}, // Quoted empties are arguments, matching shell behavior
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d args, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

func TestEscape(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: "''",
		},
		{
			name:     "simple safe word is unchanged",
			input:    "hello",
			expected: "hello",
		},
		{
			name:     "safe punctuation is unchanged",
			input:    "a-b_c.d/e@f%g=h+i,j:k",
			expected: "a-b_c.d/e@f%g=h+i,j:k",
		},
		{
			name:     "digits and letters",
			input:    "test123ABC",
			expected: "test123ABC",
		},
		{
			name:     "space triggers quoting",
			input:    "hello world",
			expected: "'hello world'",
		},
		{
			name:     "glob characters",
			input:    "*.txt",
			expected: "'*.txt'",
		},
		{
			name:     "question mark",
			input:    "file?.log",
			expected: "'file?.log'",
		},
		{
			name:     "variable expansion prevented",
			input:    "$HOME",
			expected: "'$HOME'",
		},
		{
			name:     "command substitution prevented",
			input:    "$(rm -rf /)",
			expected: "'$(rm -rf /)'",
		},
		{
			name:     "backtick prevented",
			input:    "`whoami`",
			expected: "'`whoami`'",
		},
		{
			name:     "semicolon does not chain commands",
			input:    "echo hi; rm -rf /",
			expected: "'echo hi; rm -rf /'",
		},
		{
			name:     "pipe character",
			input:    "a|b",
			expected: "'a|b'",
		},
		{
			name:     "redirection characters",
			input:    ">out 2>&1",
			expected: "'>out 2>&1'",
		},
		{
			name:     "ampersand",
			input:    "bg &",
			expected: "'bg &'",
		},
		{
			name:     "parentheses",
			input:    "(sub shell)",
			expected: "'(sub shell)'",
		},
		{
			name:     "braces",
			input:    "{a,b}",
			expected: "'{a,b}'",
		},
		{
			name:     "brackets",
			input:    "[ -f x ]",
			expected: "'[ -f x ]'",
		},
		{
			name:     "hash and exclamation",
			input:    "#!comment",
			expected: "'#!comment'",
		},
		{
			name:     "tilde prevents home expansion",
			input:    "~/docs",
			expected: "'~/docs'",
		},
		{
			name:     "caret",
			input:    "a^b",
			expected: "'a^b'",
		},
		{
			name:     "double quote inside value",
			input:    `say "hi"`,
			expected: `'say "hi"'`,
		},
		{
			name:     "single quote uses the quote idiom",
			input:    "it's",
			expected: `'it'"'"'s'`,
		},
		{
			name:     "only a single quote",
			input:    "'",
			expected: `''"'"''`,
		},
		{
			name:     "multiple single quotes",
			input:    "''",
			expected: `''"'"''"'"''`,
		},
		{
			name:     "quote adjacent to space",
			input:    "don't do this",
			expected: `'don'"'"'t do this'`,
		},
		{
			name:     "newline is quoted literally",
			input:    "line1\nline2",
			expected: "'line1\nline2'",
		},
		{
			name:     "tab is quoted",
			input:    "a\tb",
			expected: "'a\tb'",
		},
		{
			name:     "backslash is quoted literally",
			input:    `C:\path\to`,
			expected: `'C:\path\to'`,
		},
		{
			name:     "unicode is quoted for portability",
			input:    "世界",
			expected: "'世界'",
		},
		{
			name:     "unicode with special char",
			input:    "你好 世界",
			expected: "'你好 世界'",
		},
		{
			name:     "leading dash is preserved as argument",
			input:    "-rf",
			expected: "-rf",
		},
		{
			name:     "injection attempt fully neutralised",
			input:    "'; rm -rf /; '",
			expected: `''"'"'; rm -rf /; '"'"''`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := shellparser.Escape(tt.input)
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.input, err)
			}
			if got != tt.expected {
				t.Errorf("Escape(%q): expected %q, got %q", tt.input, tt.expected, got)
			}
		})
	}
}

// TestEscapeRoundTrip verifies that whatever Escape produces is parsed back by
// Parse into exactly one argument equal to the original input.
func TestEscapeRoundTrip(t *testing.T) {
	inputs := []string{
		"",
		"hello",
		"hello world",
		"  leading and trailing  ",
		"*",
		"$HOME",
		"$(echo pwned)",
		"`id`",
		"a;b",
		"a|b",
		"a&b",
		">file",
		"(paren)",
		"{brace}",
		"[bracket]",
		"#hash",
		"!bang",
		"~user",
		"café",
		"世界",
		`quote"dquote`,
		"single'quote",
		"both'\"quotes",
		"back\\slash",
		"new\nline",
		"tab\tchar",
		"'; rm -rf /; '",
		"\\\n",
	}

	for _, in := range inputs {
		escaped, err := shellparser.Escape(in)
		if err != nil {
			t.Errorf("Escape(%q) returned error: %v", in, err)
			continue
		}

		args, err := shellparser.Parse(escaped)
		if err != nil {
			t.Errorf("Parse(Escape(%q)) returned error: %v (escaped=%q)", in, err, escaped)
			continue
		}
		if len(args) != 1 {
			t.Errorf("Parse(Escape(%q)): expected 1 arg, got %d: %q (escaped=%q)", in, len(args), args, escaped)
			continue
		}
		if args[0] != in {
			t.Errorf("Parse(Escape(%q)): round-trip mismatch, got %q (escaped=%q)", in, args[0], escaped)
		}
	}
}

// TestWhitespaceSeparators verifies that newlines and carriage returns
// separate words outside quotes, matching shell word splitting (issue 6).
func TestWhitespaceSeparators(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "newline separates arguments",
			input:    "ls\ncmd",
			expected: []string{"ls", "cmd"},
		},
		{
			name:     "carriage return separates arguments",
			input:    "ls\r\ncmd",
			expected: []string{"ls", "cmd"},
		},
		{
			name:     "mixed whitespace runs collapse",
			input:    " a \t\n b\n",
			expected: []string{"a", "b"},
		},
		{
			name:     "newline inside quotes does not separate",
			input:    "\"a\nb\"",
			expected: []string{"a\nb"},
		},
		{
			name:     "newline inside single quotes does not separate",
			input:    "'a\nb'",
			expected: []string{"a\nb"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d args, got %d: %q", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

// TestInvalidUTF8Preserved verifies that invalid UTF-8 bytes in the input are
// preserved verbatim instead of being replaced with U+FFFD.
func TestInvalidUTF8Preserved(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "invalid byte outside quotes is preserved",
			input:    "cmd \xff foo",
			expected: []string{"cmd", "\xff", "foo"},
		},
		{
			name:     "invalid byte inside quotes is preserved",
			input:    "\"a\x80b\"",
			expected: []string{"a\x80b"},
		},
		{
			name:     "truncated multi-byte sequence is preserved",
			input:    "\"\xe2\x82\"", // truncated euro sign
			expected: []string{"\xe2\x82"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := shellparser.Parse(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d args, got %d: %q", len(tt.expected), len(result), result)
			}
			for i, arg := range result {
				if arg != tt.expected[i] {
					t.Errorf("arg[%d]: expected %q, got %q", i, tt.expected[i], arg)
				}
			}
		})
	}
}

// TestEscapeNUL verifies that Escape refuses strings containing NUL bytes,
// which no shell or exec interface can carry (issue 8).
func TestEscapeNUL(t *testing.T) {
	tests := []string{
		"\x00",
		"hello\x00world",
		"trailing\x00",
	}

	for _, in := range tests {
		got, err := shellparser.Escape(in)
		if !errors.Is(err, shellparser.ErrNUL) {
			t.Errorf("Escape(%q): expected ErrNUL, got err=%v result=%q", in, err, got)
		}
		if got != "" {
			t.Errorf("Escape(%q): expected empty result on error, got %q", in, got)
		}
	}
}
