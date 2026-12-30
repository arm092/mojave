package mojave

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	b, e := c.CombinedOutput()
	if e != nil {
		t.Fatalf("git %v: %v: %s", args, e, b)
	}
	return strings.TrimSpace(string(b))
}
func put(t *testing.T, dir, name, value string) {
	t.Helper()
	if e := os.WriteFile(filepath.Join(dir, name), []byte(value), 0644); e != nil {
		t.Fatal(e)
	}
}
func repo(t *testing.T, namespace string, deps map[string]Dependency) string {
	t.Helper()
	d := t.TempDir()
	gitTest(t, d, "init")
	put(t, d, "lib.ghi", "namespace "+namespace+";\n")
	b, _ := json.Marshal(Manifest{Version: 1, Name: strings.Replace(namespace, ".", "/", 1), Dependencies: deps})
	put(t, d, "mojave.json", string(b))
	commit(t, d)
	gitTest(t, d, "tag", "v1.0.0")
	return d
}
func commit(t *testing.T, d string) string {
	t.Helper()
	gitTest(t, d, "add", ".")
	gitTest(t, d, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "fixture")
	return gitTest(t, d, "rev-parse", "HEAD")
}

// A moved upstream branch must never change an installed locked dependency.
func TestLockedInstallAndExplicitUpdate(t *testing.T) {
	ctx := context.Background()
	p := t.TempDir()
	r := repo(t, "math", nil)
	if e := Add(ctx, p, "math", r, "HEAD"); e != nil {
		t.Fatal(e)
	}
	lockBefore, e := os.ReadFile(filepath.Join(p, "mojave.lock"))
	if e != nil {
		t.Fatal(e)
	}
	put(t, r, "lib.ghi", "namespace math;\n// next version\n")
	commit(t, r)
	if e = Install(ctx, p); e != nil {
		t.Fatal(e)
	}
	lockAfter, _ := os.ReadFile(filepath.Join(p, "mojave.lock"))
	if string(lockAfter) != string(lockBefore) {
		t.Fatal("install updated lock")
	}
	if e = os.RemoveAll(filepath.Join(p, ".ghi", "packages")); e != nil {
		t.Fatal(e)
	}
	if e = Install(ctx, p); e != nil {
		t.Fatal(e)
	}
	roots, e := SourceRoots(p)
	if e != nil || len(roots) != 1 {
		t.Fatalf("roots %v: %v", roots, e)
	}
	data, _ := os.ReadFile(filepath.Join(roots[0].Path, "lib.ghi"))
	if strings.Contains(string(data), "next version") {
		t.Fatal("install followed branch instead of lock")
	}
	if e = Update(ctx, p); e != nil {
		t.Fatal(e)
	}
	data, _ = os.ReadFile(filepath.Join(roots[0].Path, "lib.ghi"))
	if !strings.Contains(string(data), "next version") {
		t.Fatal("explicit update did not update")
	}
	put(t, roots[0].Path, "lib.ghi", "tampered")
	if _, e = SourceRoots(p); e == nil || !strings.Contains(e.Error(), "integrity") {
		t.Fatalf("tamper accepted: %v", e)
	}
}

func TestTransitiveTagsConflictAndRemove(t *testing.T) {
	ctx := context.Background()
	p := t.TempDir()
	leaf := repo(t, "leaf", nil)
	parent := repo(t, "parent", map[string]Dependency{"leaf": {Repository: leaf, Ref: "v1.0.0"}})
	if e := Add(ctx, p, "parent", parent, "v1.0.0"); e != nil {
		t.Fatal(e)
	}
	roots, e := SourceRoots(p)
	if e != nil || len(roots) != 2 || roots[0].Namespace != "leaf" {
		t.Fatalf("transitive roots %v %v", roots, e)
	}
	if e = Add(ctx, p, "leaf", leaf, "HEAD"); e == nil || !strings.Contains(e.Error(), "conflict") {
		t.Fatalf("expected namespace conflict: %v", e)
	}
	roots, e = SourceRoots(p)
	if e != nil || len(roots) != 2 {
		t.Fatalf("failed add damaged installation: %v %v", roots, e)
	}
	if e = Remove(ctx, p, "parent"); e != nil {
		t.Fatal(e)
	}
	roots, e = SourceRoots(p)
	if e != nil || len(roots) != 0 {
		t.Fatalf("remove left dependencies: %v %v", roots, e)
	}
}

func TestQualifiedIdentitiesInstallAndReplay(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	first := repo(t, "arm092.migrations", nil)
	second := repo(t, "someone.migrations", nil)
	if e := Add(ctx, root, "arm092/migrations", first, "v1.0.0"); e != nil {
		t.Fatal(e)
	}
	if e := Add(ctx, root, "someone/migrations", second, "v1.0.0"); e != nil {
		t.Fatal(e)
	}
	manifest, e := readManifest(root)
	if e != nil || len(manifest.Dependencies) != 2 {
		t.Fatalf("qualified manifest: %v %v", manifest, e)
	}
	before, e := os.ReadFile(filepath.Join(root, "mojave.lock"))
	if e != nil {
		t.Fatal(e)
	}
	var lock Lock
	if e = json.Unmarshal(before, &lock); e != nil || len(lock.Packages) != 2 {
		t.Fatalf("qualified lock: %v %v", lock, e)
	}
	for _, p := range lock.Packages {
		if p.Identity == "" || p.Namespace != strings.ReplaceAll(p.Identity, "/", ".") {
			t.Fatalf("identity lost in lock: %+v", p)
		}
	}
	if e = os.RemoveAll(filepath.Join(root, ".ghi", "packages")); e != nil {
		t.Fatal(e)
	}
	if e = Install(ctx, root); e != nil {
		t.Fatal(e)
	}
	after, e := os.ReadFile(filepath.Join(root, "mojave.lock"))
	if e != nil || string(before) != string(after) {
		t.Fatal("locked replay changed qualified graph", e)
	}
	roots, e := SourceRoots(root)
	if e != nil || len(roots) != 2 || roots[0].Namespace != "arm092.migrations" || roots[1].Namespace != "someone.migrations" {
		t.Fatalf("qualified source roots: %v %v", roots, e)
	}
	for _, source := range roots {
		if filepath.Base(source.Path) != source.Namespace {
			t.Fatalf("unexpected package path: %+v", source)
		}
	}
}

func TestQualifiedTransitiveIdentityAndLegacyCollision(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	leaf := repo(t, "arm092.migrations", nil)
	parent := repo(t, "vendor.bundle", map[string]Dependency{"arm092/migrations": {Repository: leaf, Ref: "v1.0.0"}})
	if e := Add(ctx, root, "vendor/bundle", parent, "v1.0.0"); e != nil {
		t.Fatal(e)
	}
	roots, e := SourceRoots(root)
	if e != nil || len(roots) != 2 || roots[0].Namespace != "arm092.migrations" {
		t.Fatalf("transitive identity: %v %v", roots, e)
	}
	if e = Add(ctx, root, "arm092.migrations", leaf, "v1.0.0"); e == nil || !strings.Contains(e.Error(), "conflict") {
		t.Fatalf("legacy alias collision accepted: %v", e)
	}
	if e = Remove(ctx, root, "vendor/bundle"); e != nil {
		t.Fatal(e)
	}
	if roots, e = SourceRoots(root); e != nil || len(roots) != 0 {
		t.Fatalf("transitive remove failed: %v %v", roots, e)
	}
	if e = Add(ctx, root, "arm092.migrations", leaf, "v1.0.0"); e != nil {
		t.Fatalf("legacy namespace rejected: %v", e)
	}
}

func TestQualifiedIdentityRejectsAmbiguityAndLockTampering(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	library := repo(t, "arm092.migrations", nil)
	for _, identity := range []string{"arm-092/migrations", "arm092/migrations-more", "arm092/../migrations", "arm092\\migrations", "/migrations", "arm092/", "arm092/migrations/extra", "for/migrations", "arm092/type", "namespace/pkg", "arm092/class", "match/pkg", "arm092/match", "_/migrations"} {
		if e := Add(ctx, root, identity, library, "v1.0.0"); e == nil || !strings.Contains(e.Error(), "invalid") {
			t.Fatalf("accepted ambiguous identity %q: %v", identity, e)
		}
	}
	if e := Add(ctx, root, "arm092/migrations", library, "v1.0.0"); e != nil {
		t.Fatal(e)
	}
	if e := Add(ctx, root, "ARM092/migrations", library, "v1.0.0"); e == nil || !strings.Contains(e.Error(), "conflict") {
		t.Fatalf("case collision accepted: %v", e)
	}
	var lock Lock
	if e := readJSON(filepath.Join(root, "mojave.lock"), &lock); e != nil {
		t.Fatal(e)
	}
	lock.Packages[0].Identity = "someone/migrations"
	if e := writeJSON(filepath.Join(root, "mojave.lock"), lock); e != nil {
		t.Fatal(e)
	}
	if _, e := SourceRoots(root); e == nil || !strings.Contains(e.Error(), "identity") {
		t.Fatalf("lock identity tampering accepted: %v", e)
	}
}

func TestInvalidInputsAndCancellation(t *testing.T) {
	p := t.TempDir()
	if roots, e := SourceRoots(p); e != nil || len(roots) != 0 {
		t.Fatal(roots, e)
	}
	for _, n := range []string{"../escape", "main", "ghi.net", "a/b", "A..B"} {
		if e := Add(context.Background(), p, n, "/missing", "HEAD"); e == nil {
			t.Fatalf("accepted namespace %q", n)
		}
	}
	for _, r := range []string{"--upload-pack=evil", "ext::evil"} {
		if e := Add(context.Background(), p, "valid", r, "HEAD"); e == nil {
			t.Fatalf("accepted repository %q", r)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := Add(ctx, p, "valid", "/missing", "HEAD"); e == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestLockMismatchAndMissingCacheIntegrity(t *testing.T) {
	ctx := context.Background()
	p := t.TempDir()
	r := repo(t, "lib", nil)
	if e := Add(ctx, p, "lib", r, "v1.0.0"); e != nil {
		t.Fatal(e)
	}
	var l Lock
	if e := readJSON(filepath.Join(p, "mojave.lock"), &l); e != nil {
		t.Fatal(e)
	}
	l.Packages[0].Integrity = strings.Repeat("0", 64)
	b, _ := json.Marshal(l)
	put(t, p, "mojave.lock", string(b))
	if e := os.RemoveAll(filepath.Join(p, ".ghi", "packages")); e != nil {
		t.Fatal(e)
	}
	if e := Install(ctx, p); e == nil || !strings.Contains(e.Error(), "integrity") {
		t.Fatalf("download integrity mismatch accepted: %v", e)
	}
	put(t, p, "mojave.json", `{"version":1,"dependencies":{"lib":{"repository":"missing","ref":"HEAD"}}}`)
	if e := Install(ctx, p); e == nil || !strings.Contains(e.Error(), "does not match") {
		t.Fatalf("install resolved changed manifest silently: %v", e)
	}
}

func TestRejectsGitSymlinkWithoutChangingProject(t *testing.T) {
	ctx := context.Background()
	p := t.TempDir()
	r := repo(t, "lib", nil)
	put(t, r, "link.txt", "../../outside")
	blob := gitTest(t, r, "hash-object", "-w", "link.txt")
	gitTest(t, r, "update-index", "--add", "--cacheinfo", "120000,"+blob+",escape")
	gitTest(t, r, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "symlink")
	if e := Add(ctx, p, "lib", r, "HEAD"); e == nil || !strings.Contains(e.Error(), "symlinks") {
		t.Fatalf("Git symlink accepted: %v", e)
	}
	if _, e := os.Stat(filepath.Join(p, "mojave.json")); !os.IsNotExist(e) {
		t.Fatal("failed add changed manifest")
	}
}

func TestRejectsPortablePathCollision(t *testing.T) {
	r := repo(t, "lib", nil)
	blob := gitTest(t, r, "hash-object", "lib.ghi")
	gitTest(t, r, "-c", "core.protectNTFS=false", "update-index", "--add", "--cacheinfo", "100644,"+blob+",NUL.ghi")
	gitTest(t, r, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "reserved file")
	if e := Add(context.Background(), t.TempDir(), "lib", r, "HEAD"); e == nil {
		t.Fatalf("reserved archive filename accepted: %v", e)
	}
}

func TestRequiredPackageName(t *testing.T) {
	dir := t.TempDir()
	const name = "acme/http"
	if _, err := readPackageManifest(dir, name); err == nil {
		t.Fatal("accepted absent package manifest")
	}
	for _, data := range []string{`{}`, `{"name":null}`, `{"name":""}`, `{"name":"acme.http"}`, `{"name":"Acme/http"}`, `{"name":"other/http"}`, `{"name":"acme/../http"}`} {
		put(t, dir, "mojave.json", data)
		if _, err := readPackageManifest(dir, name); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestPackageNameEnforcedForDirectAndTransitiveDependencies(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	put(t, root, "mojave.json", `{"version":1,"name":"local/app"}`)
	leaf := repo(t, "acme.http", nil)
	if err := Add(ctx, root, "other/http", leaf, "HEAD"); err == nil || !strings.Contains(err.Error(), "name conflict") {
		t.Fatalf("wrong identity: %v", err)
	}
	put(t, leaf, "mojave.json", `{"version":1}`)
	commit(t, leaf)
	parent := repo(t, "vendor.bundle", map[string]Dependency{"acme/http": {Repository: leaf, Ref: "HEAD"}})
	if err := Add(ctx, root, "vendor/bundle", parent, "HEAD"); err == nil || !strings.Contains(err.Error(), "non-empty name") {
		t.Fatalf("unnamed transitive package: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "mojave.lock")); !os.IsNotExist(err) {
		t.Fatal("failed add wrote a lock")
	}
	if err := Add(ctx, root, "acme/http", leaf, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	m, err := readManifest(root)
	if err != nil || m.Name != "local/app" {
		t.Fatalf("lost root name: %+v %v", m, err)
	}
}

func TestOldLockCannotBypassPackageName(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	r := repo(t, "acme.http", nil)
	if err := Add(ctx, root, "acme/http", r, "HEAD"); err != nil {
		t.Fatal(err)
	}
	var l Lock
	if err := readJSON(filepath.Join(root, "mojave.lock"), &l); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(root, ".ghi", "packages", "acme.http")
	for _, dir := range []string{cache, r} {
		put(t, dir, "mojave.json", `{"version":1}`)
	}
	l.Packages[0].Commit = commit(t, r)
	h, err := treeHash(cache)
	if err != nil {
		t.Fatal(err)
	}
	l.Packages[0].Integrity = h
	if err = writeJSON(filepath.Join(root, "mojave.lock"), l); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "non-empty name") {
			t.Fatalf("expected missing name, got %v", err)
		}
	}
	check(Install(ctx, root))
	_, err = SourceRoots(root)
	check(err)
	if err = os.RemoveAll(cache); err != nil {
		t.Fatal(err)
	}
	check(Install(ctx, root))
}
