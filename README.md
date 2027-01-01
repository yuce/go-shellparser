# go-shellparser

## Overview

`go-shellparser` is a Go library that parses shell command strings according to Bash quoting and escaping rules.
It provides a simple API to split a shell command string into individual arguments while respecting quote boundaries and escape sequences, plus the inverse operation (`Escape`) for quoting a value so that a shell passes it to a command as exactly one argument.

The module is dependency-free (standard library only). Note that the package name
is `shellparser`, which differs from the module path `github.com/yuce/go-shellparser`.

## API

```go
// Parse splits a shell command string into arguments.
func Parse(input string) ([]string, error)

// Escape quotes a value so a POSIX shell passes it as exactly one argument.
func Escape(input string) (string, error)

// ErrNUL is returned by Escape when the input contains a NUL byte.
var ErrNUL = errors.New("shellparser: string contains NUL byte")
```

## Parsing Rules

The parser follows Bash quoting and escaping conventions:

### 1. Single Quotes (`'`)

- Everything between single quotes is treated literally.
- No escape sequences are processed inside single quotes.
- Single quotes cannot be escaped within single quotes.
- Example: `'hello''world'` is parsed as: `"helloworld"` (adjacent quoted sections concatenate)

### 2. Double Quotes (`"`)

- Inside double quotes a backslash only escapes `$`, `` ` ``, `"`, `\` and newline,
  following POSIX/bash rules; for any other character the backslash is kept literally.
  - `\"` becomes `"`
  - `\\` becomes `\`
  - `\$` becomes `$`, ``\``` becomes `` ` `` (expansion/substitution neutralised)
  - `\` followed by a newline is a line continuation and is removed (joins the lines)
  - `"a\nb"` is parsed literally as `a\nb` (backslash and `n`), as in bash
- Variable expansion, command substitution, and arithmetic expansion are NOT performed (this is a lexer/parser only).
- A single quote inside double quotes (and vice versa) needs no escaping: the two
  quote types nest independently, exactly as in bash.

### 3. Unquoted Characters

- Outside of quotes, whitespace (spaces, tabs, newlines, carriage returns) separates arguments.
  This is a syntactic approximation of shell word splitting: real shells also honour `IFS`.
- Backslash (`\`) at the end of a line continues the argument on the next line.
- Backslash before any other character removes its special meaning (e.g., `\*` becomes `*`).
  A trailing backslash at end of input is dropped, matching bash.

### 4. Line Continuation (`\`)

- A backslash followed by a newline character (`\n`) causes the argument to continue on the next line.
- The backslash and newline are removed from the output.
- This works both outside quotes and inside double quotes (matching bash); the pair is simply removed.
- A backslash followed by a carriage return (`\r`) is also treated as a line continuation
  outside and inside quotes; real bash only removes backslash-newline, so this is a
  deliberate tolerance of CR-based line endings.
- Note the pair must be *adjacent*: in `echo hello\ \n world` (backslash, space, newline)
  the backslash escapes the space and the newline still separates arguments.

### 5. Quote Matching

- Unclosed quotes result in an error with location information, for example
  `unclosed quote at position 0-9: unterminated single quote`. Positions are rune
  offsets into the decoded input: the offset of the opening quote and the length of
  the input.
- Quote types nest independently, so `"a' b"` and `'a" b'` are valid arguments.
  A mismatch is only an error when the opened quote is never closed.

### 6. Empty Arguments and Invalid UTF-8

- Empty quoted strings (`""`, `''`) produce an empty argument, matching how a shell passes them to a command.
- Invalid UTF-8 bytes in the input are preserved verbatim in the parsed arguments; they are never replaced with `U+FFFD`.

### 7. Return Value Contract

- `Parse` returns a non-nil slice on success: empty input (or whitespace only) yields an empty, non-nil slice, and errors yield a nil slice. Callers may simply check `len(args)` before indexing.

## Escaping

`Escape` is the inverse operation: it turns an arbitrary string into a token that a
POSIX shell (bash, dash, zsh and friends) will hand to a command as exactly one
argument.

- If every character of the input is inert to the shell (ASCII letters, digits and
  `_@%+=:,./-`), the input is returned unchanged. The safe set is ASCII-only, so
  non-ASCII text (e.g. `世界`) is always quoted.
- Otherwise the value is wrapped in single quotes, which suppresses parameter
  expansion, command substitution, globbing and word splitting.
- Since a single quote cannot be represented inside single quotes, each `'` is
  emitted using the `'"'"'` idiom (close quote, double-quoted quote, reopen quote).
- The empty string becomes `''`, so an empty argument survives instead of vanishing.
- Inputs containing a NUL byte (`\x00`) are rejected with `ErrNUL`: shells truncate
  command strings at NUL silently, so such input cannot be represented faithfully.
  The returned error wraps `ErrNUL` and reports the byte offset, so test with
  `errors.Is(err, shellparser.ErrNUL)`.
- The output is intended for POSIX shells only (e.g. `sh -c`); it is **not** safe for
  `csh` or `fish`, which use different quoting and escape idioms. Whether an escaped
  argument that looks like an option (e.g. `-rf`) is consumed as a flag depends on the
  final command; pass `--` before untrusted arguments where the command supports it.

### Examples

```go
// Simple arguments
args, err := shellparser.Parse("ls -la /tmp")
// args == []string{"ls", "-la", "/tmp"}, err == nil

// Single quotes
args, _ = shellparser.Parse("'hello world'")
// args == []string{"hello world"}

// Double quotes: backslash before 'n' is literal, as in bash
args, _ = shellparser.Parse(`"hello\nworld"`)
// args == []string{`hello\nworld`}

// Backslash-dollar inside double quotes is neutralised
args, _ = shellparser.Parse(`"a\$b"`)
// args == []string{"a$b"}

// Mixed quotes
args, _ = shellparser.Parse(`echo 'single' "double"`)
// args == []string{"echo", "single", "double"}

// Adjacent quoted sections concatenate
args, _ = shellparser.Parse("'hello''world'")
// args == []string{"helloworld"}

// An empty quoted string still yields an argument
args, _ = shellparser.Parse(`cmd ""`)
// args == []string{"cmd", ""}

// Line continuation: the backslash-newline pair is removed
args, _ = shellparser.Parse("echo hel\\\nlo")
// args == []string{"echo", "hello"}

// Unclosed quote - returns an error and a nil slice
args, err = shellparser.Parse("'unclosed")
// args == nil, err == "unclosed quote at position 0-9: unterminated single quote"
```

### Escaping examples

```go
s, err := shellparser.Escape("hello")       // s == "hello"           (no quoting needed)
s, _ = shellparser.Escape("hello world")    // s == "'hello world'"
s, _ = shellparser.Escape("$HOME")          // s == "'$HOME'"         (no expansion)
s, _ = shellparser.Escape("*.txt")          // s == "'*.txt'"         (no globbing)
s, _ = shellparser.Escape("it's")           // s == `'it'"'"'s'`
s, _ = shellparser.Escape("")               // s == "''"
s, _ = shellparser.Escape("'; rm -rf /; '")
// s == `''"'"'; rm -rf /; '"'""''` — the injection is neutralised

_, err = shellparser.Escape("a\x00b")
// err == "shellparser: string contains NUL byte at byte offset 1"
// errors.Is(err, shellparser.ErrNUL) == true
```

## Usage

```go
package main

import (
    "fmt"

    "github.com/yuce/go-shellparser"
)

func main() {
    args, err := shellparser.Parse("echo 'Hello, World!'")
    if err != nil {
        fmt.Printf("Error: %v\n", err)
        return
    }

    for _, arg := range args {
        fmt.Printf("%q\n", arg)
    }

    // And the inverse: quote a value so the shell passes it as one argument.
    quoted, err := shellparser.Escape("it's; rm -rf /")
    if err != nil {
        fmt.Printf("Error: %v\n", err)
        return
    }
    fmt.Printf("sh -c %s\n", quoted)
}
```

A runnable version lives in `example/main.go`.

## Testing

The test suite checks `Parse` against real `bash` word splitting and feeds `Escape`
output through `/bin/sh` to confirm each escaped value arrives as exactly one
argument (both skip cleanly when the respective shell is unavailable):

```sh
go test ./...
```