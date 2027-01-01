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

	fmt.Println()
	fmt.Println("Escaping:")
	for _, s := range []string{"hello", "hello world", "$HOME", "*.txt", "it's", ""} {
		escaped, err := shellparser.Escape(s)
		if err != nil {
			fmt.Printf("%-16q -> error: %v\n", s, err)
			continue
		}
		fmt.Printf("%-16q -> %s\n", s, escaped)
	}

	fmt.Println()
	fmt.Println("Round-trip (Parse(Escape(s))):")
	for _, s := range []string{"", "hello world", "it's", "$(rm -rf /)", "世界"} {
		escaped, err := shellparser.Escape(s)
		if err != nil {
			fmt.Printf("%-16q -> error: %v\n", s, err)
			continue
		}
		back, err := shellparser.Parse(escaped)
		if err != nil || len(back) != 1 || back[0] != s {
			fmt.Printf("%-16q -> round-trip FAILED (escaped=%q, parsed=%q, err=%v)\n", s, escaped, back, err)
			continue
		}
		fmt.Printf("%-16q -> %-30q -> %q\n", s, escaped, back[0])
	}
}
