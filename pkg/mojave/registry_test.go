package mojave

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicationValidation(t *testing.T) {
	const name = "arm092/http"
	const base = "https://github.com/arm092/"
	valid := publication{name, base + "ghi-http.git", "v0.1.0", []string{"v0.1.0"}, strings.Repeat("a", 40)}
	if err := valid.validate(name); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"http://github.com/arm092/x.git", "https://github.com.evil.test/arm092/x.git", "https://user@github.com/arm092/x.git", "https://github.com/-invalid/x.git", base + "../x.git", base + "x.git?foo", base + "x.git#tag", base + "%2Fx.git", "file:///x.git"} {
		p := valid
		p.Repository = url
		if p.validate(name) == nil {
			t.Errorf("accepted %q", url)
		}
	}
	for _, sha := range []string{"", strings.Repeat("A", 40), strings.Repeat("a", 64), strings.Repeat("0", 40)} {
		p := valid
		p.Commit = sha
		if p.validate(name) == nil {
			t.Errorf("accepted %q", sha)
		}
	}
	for _, version := range []string{"", "HEAD", "v1", "v1.0", "v1.02.3"} {
		p := valid
		p.Version = version
		p.Versions = []string{version}
		if p.validate(name) == nil {
			t.Errorf("accepted %q", version)
		}
	}
	if valid.validate("arm092/other") == nil || valid.validate("acme/http") == nil || valid.validate("Arm092/http") == nil {
		t.Error("accepted wrong package")
	}
	valid.Versions = nil
	if valid.validate(name) == nil {
		t.Error("accepted unpublished version")
	}
}

func TestPublishedTagAndLockedInstall(t *testing.T) {
	ctx := context.Background()
	project := t.TempDir()
	local := repo(t, "acme.http", nil)
	sha := gitTest(t, local, "rev-parse", "HEAD")
	const name = "acme/http"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != "/api/v1/packages/acme/http" {
			t.Errorf("unexpected request %s %s", r.Method, r.RequestURI)
		}
		json.NewEncoder(w).Encode(publication{name, "https://github.com/example-team/ghi-http.git", "v1.0.0", []string{"v1.0.0"}, sha})
	}))
	defer server.Close()
	t.Setenv("MOJAVE_REGISTRY_URL", server.URL)
	p, err := lookup(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	server.Close()
	// Substitute a real local Git fixture only after validating the registry URL.
	d := Dependency{local, p.Version}
	if err = add(ctx, project, name, d, &p); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(project)
	if err != nil || m.Dependencies[name] != d {
		t.Fatalf("manifest %+v: %v", m, err)
	}
	lock, err := readLock(project, m)
	if err != nil || len(lock.Packages) != 1 || lock.Packages[0].Commit != sha || lock.Packages[0].Identity != name {
		t.Fatalf("lock %+v: %v", lock, err)
	}
	put(t, local, "lib.ghi", "// changed")
	commit(t, local)
	gitTest(t, local, "tag", "-f", p.Version)
	if err = add(ctx, project, name, d, &p); err == nil || !strings.Contains(err.Error(), "commit mismatch") {
		t.Fatalf("moved tag: %v", err)
	}
	if err = os.RemoveAll(filepath.Join(project, ".ghi", "packages")); err != nil {
		t.Fatal(err)
	}
	if err = Install(ctx, project); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(project, ".ghi", "packages", "acme.http", "lib.ghi"))
	if err != nil || string(b) != "namespace acme.http;\n" {
		t.Fatalf("locked source %q: %v", b, err)
	}
}
