package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"github.com/arm092/mojave/pkg/mojave"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoCommandsManageManifest(t *testing.T) {
	const modulePath = "example.test/cli"
	const mod = "module example.test/cli\n\ngo 1.26.0\n"
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	for name, source := range map[string]string{"go.mod": mod, "cli.go": "package cli\n"} {
		w, e := z.Create(modulePath + "@v1.0.0/" + name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(source)); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/example.test/cli/@v/list":
			w.Write([]byte("v1.0.0\n"))
		case "/example.test/cli/@v/v1.0.0.info", "/example.test/cli/@latest":
			w.Write([]byte(`{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}`))
		case "/example.test/cli/@v/v1.0.0.mod":
			w.Write([]byte(mod))
		case "/example.test/cli/@v/v1.0.0.zip":
			w.Write(archive.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GOPROXY", server.URL)
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOFLAGS", "-modcacherw")
	t.Setenv("GOMODCACHE", t.TempDir())
	root := t.TempDir()
	t.Chdir(root)
	for _, suffix := range []string{"@v1.0.0", ""} {
		if e := run(context.Background(), []string{"add", "go:" + modulePath + suffix}); e != nil {
			t.Fatal(e)
		}
		data, e := os.ReadFile(filepath.Join(root, "mojave.json"))
		if e != nil {
			t.Fatal(e)
		}
		var manifest mojave.Manifest
		if e = json.Unmarshal(data, &manifest); e != nil {
			t.Fatal(e)
		}
		expected := "v1.0.0"
		if suffix == "" {
			expected = "latest"
		}
		if manifest.GoDependencies[modulePath] != expected {
			t.Fatalf("CLI stored incorrect requested version: %s", data)
		}
		if _, _, found, e := mojave.GoModuleFiles(root); e != nil || !found {
			t.Fatalf("CLI add did not lock Go module: %v %v", found, e)
		}
		if e := run(context.Background(), []string{"remove", "go:" + modulePath}); e != nil {
			t.Fatal(e)
		}
		if _, _, found, e := mojave.GoModuleFiles(root); e != nil || found {
			t.Fatalf("remove last Go module left native graph: %v %v", found, e)
		}
	}
	if e := run(context.Background(), []string{"add", "go:../escape@v1.0.0"}); e == nil {
		t.Fatal("invalid Go module accepted")
	}
}

func TestShortAddRegistryErrors(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/packages/arm092/http":
			http.NotFound(w, r)
		case "/api/v1/packages/arm092/bad":
			w.Write([]byte("{"))
		case "/api/v1/packages/arm092/moved":
			http.Redirect(w, r, "/api/v1/packages/arm092/http", 302)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	defer server.Close()
	t.Setenv("MOJAVE_REGISTRY_URL", server.URL)
	for name, want := range map[string]string{"arm092/http": "mojave add arm092/http REPOSITORY [REF]", "arm092/bad": "invalid registry response", "arm092/moved": "HTTP 302", "arm092/../http": "invalid package identity", "arm092.http": "usage:"} {
		if err := run(t.Context(), []string{"add", name}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected project files: %v %v", entries, err)
	}
}
