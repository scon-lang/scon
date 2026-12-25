package migrate

import (
	"bytes"
	"os"
	"testing"

	"github.com/scon-lang/scon/internal/scalar"
	"github.com/scon-lang/scon/internal/typed"
)

func example(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../examples/" + name + ".scon")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func legacy(b []byte) []byte {
	return bytes.Replace(b, []byte("scon/draft-"), []byte("bcs/draft-"), 1)
}

func TestScalar(t *testing.T) {
	old := legacy(example(t, "discount"))
	out, err := Convert([][]byte{old})
	if err != nil {
		t.Fatal(err)
	}
	c, err := scalar.Load(out[0])
	if err != nil {
		t.Fatal(err)
	}
	if price, err := c.Evaluate(10000); err != nil || price != 9000 {
		t.Fatalf("threshold price = %v, %v", price, err)
	}
}

func TestPinnedGraph(t *testing.T) {
	for _, folder := range []string{"typed/", "guarantees/"} {
		root := legacy(example(t, folder+"checkout"))
		files := [][]byte{root}
		for _, name := range []string{"shipping", "discount"} {
			child := example(t, folder+name)
			old := legacy(child)
			files[0] = bytes.ReplaceAll(files[0], []byte(digest(child)), []byte(digest(old)))
			files = append(files, old)
		}
		out, err := Convert(files)
		if err != nil {
			t.Fatal(err)
		}
		c, err := typed.Load(out[0], out[1:]...)
		if err != nil || c.Summary().Contracts != 3 {
			t.Fatalf("could not load full migrated graph: %v", err)
		}
		for _, child := range out[1:] {
			if !bytes.Contains(out[0], []byte(digest(child))) {
				t.Fatal("pin does not match saved bytes")
			}
		}
		files[2] = append(files[2], ' ')
		if _, err := Convert(files); err == nil {
			t.Fatal("silently re-pinned modified dependency")
		}
	}
}

func TestRejectInvalid(t *testing.T) {
	newDoc := example(t, "discount")
	old := legacy(newDoc)
	duplicate := append([]byte(`{"specification":"bcs/draft-1",`), old[1:]...)
	for _, files := range [][][]byte{
		{}, {newDoc}, {duplicate}, {[]byte("true")}, {old, old},
		{old, legacy(example(t, "shipping"))}, {legacy(example(t, "typed/checkout"))},
		{bytes.Replace(old, []byte("bcs/draft-1"), []byte("bcs/draft-9"), 1)},
	} {
		if out, err := Convert(files); err == nil || out != nil {
			t.Fatal("expected conversion to fail without returning documents")
		}
	}
}
