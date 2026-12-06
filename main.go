package main

import (
	"fmt"
	"log/slog"
	"os"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] == "--version" || os.Args[1] == "-v" {
			fmt.Printf("fg-char-extract version %s\n", version)
			return
		}
	}

	filename := "db.xml"
	if len(os.Args) > 1 {
		filename = os.Args[1]
	}

	if err := run(filename); err != nil {
		slog.Error("Execution failed", "error", err)
		os.Exit(1)
	}
}

func run(filename string) error {
	return parse(filename, writeCharacter)
}
