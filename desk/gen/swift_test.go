package main

import (
	"os"
	"testing"
)

// The Swift copy of Kit must match internal/kit. If this fails, run: go run ./desk/gen
func TestSpritesAreCurrent(t *testing.T) {
	got, err := os.ReadFile("../Sprites.swift")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != Swift() {
		t.Fatal("desk/Sprites.swift is out of date: run go run ./desk/gen")
	}
}
