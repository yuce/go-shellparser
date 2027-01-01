package shellparser

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// escapeBase is the base of the sentinel rune range used to represent bytes
// that are invalid UTF-8 inside a decoded rune slice. Sentinel runes are
// emitted only by decodeRunes; encodeArg maps them back to the original byte.
//
// Caveat: the sentinel range overlaps legitimate code points above U+10FFFF
// (rune values are 21-bit, so escapeBase + b collides with real runes in
// [0x110000, 0x110100)). The parser therefore preserves bytes that are
// invalid UTF-8 verbatim, but such a byte may be re-encoded as a valid code
// point above U+10FFFF when it appears inside a quoted argument. This only
// affects inputs that are already invalid UTF-8 within that narrow range.
const escapeBase = 0x110000

// Parse parses a shell command string into individual arguments, respecting
// quote boundaries and escape sequences following Bash conventions.
//
// Escape handling follows bash:
//   - Inside single quotes every character is literal.
//   - Inside double quotes a backslash only escapes $, `, ", \ and newline
//     (backslash-newline is a line continuation and is removed); for any
//     other character the backslash is kept literally.
//   - Outside quotes a backslash removes the special meaning of the next
//     character, and backslash-newline is a line continuation. A trailing
//     backslash at end of input is dropped.
//
// Whitespace (space, tab, newline, carriage return) separates arguments.
// This is a syntactic approximation of shell word splitting: real shells
// also honour IFS and strip leading/trailing whitespace from expansions.
//
// Empty quoted strings (e.g. "" or ”) produce an empty argument, matching
// how a shell passes them to a command.
//
// Invalid UTF-8 in the input is preserved verbatim: every byte of an
// ill-formed sequence is treated as an independent character, so no data is
// lost or replaced.
//
// Note: dollar-sign expansion, command substitution, and other shell
// expansions are not performed; the result is a purely syntactic split.
//
// An input with no arguments (the empty string, or whitespace only) yields
// an empty result — the caller cannot distinguish it from a nil slice with
// len(args) == 0, so always check the length before indexing.
func Parse(input string) ([]string, error) {
	if input == "" {
		return []string{}, nil
	}

	// The input is decoded rune-by-rune. Invalid UTF-8 bytes are preserved
	// verbatim as sentinel runes; encodeArg re-emits them as the original
	// bytes when arguments are built.
	runes := decodeRunes(input)
	args := []string{}
	var currentArg []rune
	// inWord tracks whether the current word has started (via a character, an
	// escape, or a quoted section). Without it, an empty quoted string such as
	// "" or '' would contribute nothing and be silently dropped.
	inWord := false
	i := 0

	for i < len(runes) {
		r := runes[i]
		i++ // default: consume one rune; arms that need more advance i further

		switch r {
		case '\'':
			// Single quoted string - everything is literal
			startPos := i - 1

			for i < len(runes) && runes[i] != '\'' {
				i++
			}

			if i >= len(runes) {
				// Unclosed single quote. Positions are rune offsets into
				// the decoded input.
				return nil, fmt.Errorf("unclosed quote at position %d-%d: unterminated single quote", startPos, len(runes))
			}

			currentArg = append(currentArg, runes[startPos+1:i]...)
			inWord = true
			i++ // skip closing quote

		case '"':
			// Double quoted string - only $, `, ", \ and newline may be
			// escaped with a backslash; everything else keeps it literal.
			startPos := i - 1
			inWord = true

			for i < len(runes) && runes[i] != '"' {
				if runes[i] == '\\' && i+1 < len(runes) {
					nextRune := runes[i+1]
					switch nextRune {
					case '"', '\\', '$', '`':
						// For ", \\ the backslash is removed and the
						// character kept literal. For $ and ` the
						// backslash removes their special meaning
						// (expansion / substitution), making them
						// literal too.
						currentArg = append(currentArg, nextRune)
					case '\n', '\r':
						// Line continuation inside double quotes: the
						// backslash-newline pair is removed, joining lines.
						// Note: real bash only removes backslash-newline,
						// not backslash-CR; treating CR the same way is a
						// deliberate tolerance.
					default:
						// Any other character is literal, including the
						// backslash preceding it (bash: "a\nb" is a\nb).
						currentArg = append(currentArg, runes[i], nextRune)
					}
					i += 2 // consume backslash and the escaped character
				} else {
					currentArg = append(currentArg, runes[i])
					i++
				}
			}

			if i >= len(runes) {
				// Unclosed double quote. Positions are rune offsets into
				// the decoded input.
				return nil, fmt.Errorf("unclosed quote at position %d-%d: unterminated double quote", startPos, len(runes))
			}

			i++ // skip closing quote

		case '\\':
			// Backslash outside quotes
			inWord = true

			if i >= len(runes) {
				// A backslash escaping end of input is simply dropped,
				// matching bash behavior.
				continue
			}

			nextRune := runes[i]
			if nextRune == '\n' || nextRune == '\r' {
				// Line continuation - skip backslash and newline characters.
				// This effectively joins lines by removing the
				// backslash-newline.
				i++
			} else {
				// Escape removes special meaning - add the character literally.
				currentArg = append(currentArg, nextRune)
				i++
			}

		case ' ', '\t', '\n', '\r':
			// Whitespace separates arguments (only when not inside quotes)
			if inWord {
				args = append(args, string(encodeArg(currentArg)))
				currentArg = nil
				inWord = false
			}

		default:
			// Regular character
			currentArg = append(currentArg, r)
			inWord = true
		}
	}

	// Add final argument if a word was started (it may be empty, e.g. `cmd ""`).
	if inWord {
		args = append(args, string(encodeArg(currentArg)))
	}

	return args, nil
}

// encodeArg encodes a decoded rune slice (see decodeRunes) back to a byte
// slice. Sentinel runes in the escape range [escapeBase, escapeBase+256) —
// the encoding used by decodeRunes for bytes that are invalid UTF-8 — are
// emitted as their single original byte, preserving the invalid input
// verbatim instead of replacing it with U+FFFD.
func encodeArg(runes []rune) []byte {
	buf := make([]byte, 0, len(runes))
	for _, r := range runes {
		if r >= escapeBase && r < escapeBase+256 {
			buf = append(buf, byte(r-escapeBase))
			continue
		}
		buf = utf8.AppendRune(buf, r)
	}
	return buf
}

// decodeRunes converts s to a rune slice. Bytes that are invalid UTF-8 are
// encoded with the sentinel rune(escapeBase + b) so that no data is lost;
// encodeArg reverses the mapping when arguments are built.
func decodeRunes(s string) []rune {
	runes := make([]rune, 0, utf8.RuneCountInString(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			// Invalid byte: keep it verbatim as a sentinel rune.
			runes = append(runes, escapeBase+rune(s[i]))
			i++
			continue
		}
		runes = append(runes, r)
		i += size
	}
	return runes
}

// safeRunes is the set of characters that a POSIX shell does not treat
// specially when they appear in an unquoted word. Any character outside this
// set forces the argument to be quoted.
const safeRunes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@%+=:,./-"

// Escape returns a shell-escaped version of input so that it can be safely
// passed as a single argument to a POSIX shell (bash, dash, zsh and friends).
//
// The result is either the input unchanged (when every character is
// shell-inert), or the input wrapped in single quotes. Because a single quote
// cannot appear inside a single-quoted string in POSIX shells, any occurrence
// of ' is emitted as the '"'"'"' idiom (end quote, a double-quoted single
// quote, resume quote).
//
// An empty string is escaped to a pair of single quotes, which the shell
// expands to an empty argument rather than removing it entirely.
//
// Escape returns ErrNUL if input contains a NUL byte (\x00): POSIX exec
// interfaces cannot carry NUL in an argument, and shells silently truncate
// command strings at NUL, so the input can never be represented faithfully.
//
// Scope: the output is intended for POSIX shells only (e.g. `sh -c`). It is
// NOT safe for csh or fish, which use different quoting and escape idioms.
// Whether an escaped argument that looks like an option (e.g. "-rf") is
// consumed as a flag by the final command depends on the command itself;
// pass `--` before untrusted arguments where the command supports it.
func Escape(input string) (string, error) {
	// NUL bytes cannot survive the exec boundary or shell quoting at all:
	// shells truncate silently, so refuse rather than emit a truncating
	// representation.
	if i := strings.IndexByte(input, 0); i >= 0 {
		return "", fmt.Errorf("%w at byte offset %d", ErrNUL, i)
	}

	// Empty strings have no characters to test for safety, so they are handled
	// explicitly: '' is the only way to make a shell pass an empty argument.
	if input == "" {
		return "''", nil
	}

	// Fast path: nothing in the string is special to the shell, so it can be
	// used verbatim.
	safe := true
	for i := 0; i < len(input); i++ {
		if !isSafeByte(input[i]) {
			safe = false
			break
		}
	}
	if safe {
		return input, nil
	}

	var b strings.Builder
	b.Grow(len(input) + 2)
	b.WriteByte('\'')
	for _, r := range input {
		if r == '\'' {
			// Close the single-quoted section, emit a literal quote through a
			// double-quoted string, then reopen the single-quoted section.
			b.WriteString(`'"'"'`)
			continue
		}
		b.WriteRune(r)
	}
	b.WriteByte('\'')
	return b.String(), nil
}

// ErrNUL is returned by Escape when the input contains a NUL byte.
var ErrNUL = errors.New("shellparser: string contains NUL byte")

// isSafeByte reports whether b is a member of safeRunes. safeRunes is the
// single source of truth for the shell-inert character set: any rune outside
// this ASCII-only set is unsafe for an unquoted word.
func isSafeByte(b byte) bool {
	return strings.IndexByte(safeRunes, b) >= 0
}
