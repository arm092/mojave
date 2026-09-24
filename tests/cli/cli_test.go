package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionFlagsAndFailedAddAreAtomic(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "mojave")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-ldflags=-X main.version=v0.1.0", "-o", bin, "./cmd/mojave")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Mojave: %v\n%s", err, output)
	}
	project := t.TempDir()
	for _, flag := range []string{"version", "--version", "-v", "-V"} {
		cmd := exec.Command(bin, flag)
		cmd.Dir = project
		output, err := cmd.CombinedOutput()
		if err != nil || string(output) != "mojave v0.1.0\n" {
			t.Fatalf("version %s: %v\n%s", flag, err, output)
		}
	}
	cmd := exec.Command(bin, "add", "example/library", filepath.Join(project, "missing-repository"), "v1.0.0")
	cmd.Dir = project
	if output, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(output), "cannot clone") {
		t.Fatalf("failed add: %v\n%s", err, output)
	}
	for _, name := range []string{"mojave.json", "mojave.lock"} {
		if _, err := os.Stat(filepath.Join(project, name)); !os.IsNotExist(err) {
			t.Fatalf("failed add wrote %s: %v", name, err)
		}
	}
}
