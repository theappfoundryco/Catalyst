// Command gen writes desk/Sprites.swift from internal/kit, so the desktop Kit is always the same Kit as the terminal's.
// Run it from the repository root: go run ./desk/gen
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := os.WriteFile("desk/Sprites.swift", []byte(Swift()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
