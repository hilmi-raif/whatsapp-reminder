package main

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestRunUsageWhenMissingArgs(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"genhash"}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(out.String(), "Usage:") {
		t.Fatalf("expected usage text, got %q", out.String())
	}
}

func TestRunGeneratesValidBcryptLine(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"genhash", "secret123"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr=%q)", code, errBuf.String())
	}
	line := strings.TrimSpace(out.String())
	if !strings.HasPrefix(line, "ADMIN_PASSWORD_HASH='") || !strings.HasSuffix(line, "'") {
		t.Fatalf("unexpected output format: %q", line)
	}
	hash := strings.TrimSuffix(strings.TrimPrefix(line, "ADMIN_PASSWORD_HASH='"), "'")
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("secret123")); err != nil {
		t.Fatalf("generated hash does not verify: %v", err)
	}
}

func TestRunReturnsErrorForPasswordOver72Bytes(t *testing.T) {
	var out, errBuf bytes.Buffer
	tooLong := strings.Repeat("a", 80)
	code := run([]string{"genhash", tooLong}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1 for >72 byte password, got %d", code)
	}
	if !strings.Contains(errBuf.String(), "Error generating hash") {
		t.Fatalf("expected stderr error, got %q", errBuf.String())
	}
}
