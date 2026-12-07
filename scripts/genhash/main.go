package main

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		_, _ = fmt.Fprintln(stdout, "Usage: go run ./scripts/genhash <password>")
		return 1
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(args[1]), bcrypt.DefaultCost)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Error generating hash: %v\n", err)
		return 1
	}

	_, _ = fmt.Fprintf(stdout, "ADMIN_PASSWORD_HASH='%s'\n", string(hash))
	return 0
}

func main() {
	if code := run(os.Args, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}
