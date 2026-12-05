//go:build !windows

package main

import (
	"fmt"
	"os"
)

// Slicer Handoff only runs on Windows. This stub lets the routing logic be
// built and tested on other systems.
func main() {
	fmt.Fprintln(os.Stderr, "Slicer Handoff only runs on Windows.")
	os.Exit(1)
}
