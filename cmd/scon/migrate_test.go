package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrate(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "discount.bcs.json")
	dest := filepath.Join(dir, "new")
	example, err := os.ReadFile("../../examples/discount.scon")
	if err != nil {
		t.Fatal(err)
	}
	original := bytes.Replace(example, []byte("scon/draft-1"), []byte("bcs/draft-1"), 1)
	if err := os.WriteFile(src, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"migrate", src, src, "--out", dest}); err == nil {
		t.Fatal("duplicate filename accepted")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("wrote invalid graph")
	}
	args := []string{"migrate", src, "--out", dest}
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	if _, err := load(filepath.Join(dest, "discount.scon"), ""); err != nil {
		t.Fatal(err)
	}
	if err := run(args); err == nil {
		t.Fatal("overwrote existing directory")
	}
	if b, err := os.ReadFile(src); err != nil || !bytes.Equal(original, b) {
		t.Fatal("source changed")
	}
}
