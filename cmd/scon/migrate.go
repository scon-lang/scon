package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/scon-lang/scon/internal/migrate"
	"github.com/scon-lang/scon/internal/typed"
)

func runMigrate(args []string) error {
	if len(args) < 3 || args[len(args)-2] != "--out" {
		return errors.New(usage)
	}
	dir := args[len(args)-1]
	paths := args[:len(args)-2]
	if len(paths) > typed.MaxContracts {
		return errors.New("too many contract files")
	}
	var files [][]byte
	var names []string
	for _, path := range paths {
		base := filepath.Base(path)
		stem := strings.TrimSuffix(strings.TrimSuffix(base, ".bcs.json"), ".bcs")
		if stem == "" || stem == base {
			return fmt.Errorf("expected a .bcs or .bcs.json file, got %q", path)
		}
		for _, name := range names {
			if strings.EqualFold(name, stem+".scon") {
				return fmt.Errorf("duplicate output filename %q", name)
			}
		}
		data, err := snapshot(path, "", typed.MaxBytes)
		if err != nil {
			return err
		}
		files = append(files, data)
		names = append(names, stem+".scon")
	}
	converted, err := migrate.Convert(files)
	if err != nil {
		return err
	}
	output := make(map[string]string)
	for i, data := range converted {
		output[names[i]] = string(data)
	}
	return saveFiles(dir, output)
}
