package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunReportsNotImplemented(t *testing.T) {
	var stderr bytes.Buffer
	if status := run(&stderr); status == 0 {
		t.Fatal("run returned 0 although nothing is implemented")
	}
	if !strings.Contains(stderr.String(), "not implemented") {
		t.Fatalf("unexpected message: %q", stderr.String())
	}
}
