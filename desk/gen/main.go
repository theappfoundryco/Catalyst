// Command gen writes desk/Sprites.swift from internal/kit, so the desktop Kit is always the same Kit as the terminal's.
// Run it from the repository root: go run ./desk/gen. With -icon DIR it also writes the app icon's .iconset into DIR.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "-icon" {
		if err := writeIconset(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := os.WriteFile("desk/Sprites.swift", []byte(Swift()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
