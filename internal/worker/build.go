package worker

import (
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/scon-lang/scon/internal/emit"
)

// Build only the freshly generated rule in a standard-library-only module.
func buildGo(ctx context.Context, dir, exe, source string, infoTarget *Target) error {
	if err := os.Mkdir(filepath.Join(dir, "rule"), 0700); err != nil {
		return err
	}
	for path, content := range map[string][]byte{
		"go.mod":       []byte("module scon.local/comparison\n\ngo 1.25.0\n"),
		"main.go":      goDriver,
		"rule/rule.go": []byte(source),
	} {
		if err := os.WriteFile(filepath.Join(dir, path), content, 0600); err != nil {
			return err
		}
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	tool := filepath.Join(runtime.GOROOT(), "bin", "go")
	if _, err := os.Stat(tool); err != nil || !filepath.IsAbs(tool) {
		tool, err = exec.LookPath("go")
		if err != nil || !filepath.IsAbs(tool) {
			return errors.New("no local Go toolchain")
		}
	}
	build := exec.CommandContext(ctx, tool, "build", "-trimpath", "-buildvcs=false", "-mod=readonly", "-o", exe, ".")
	build.Dir = dir
	build.Env = []string{"HOME=" + dir, "GOCACHE=" + filepath.Join(cache, "go-build"), "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0"}
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("Go build: %w: %.2000s", err, out)
	}
	info, err := buildinfo.ReadFile(exe)
	if err != nil {
		return err
	}
	infoTarget.Runtime = info.GoVersion + " " + runtime.GOOS + "/" + runtime.GOARCH
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	infoTarget.BinaryHash = emit.Digest(data)
	return nil
}
