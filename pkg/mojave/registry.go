package mojave

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

type publication struct {
	Name       string   `json:"name"`
	Repository string   `json:"repository"`
	Version    string   `json:"version"`
	Versions   []string `json:"versions"`
	Commit     string   `json:"commit"`
}

var githubRepository = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9][A-Za-z0-9-]{0,38})/([A-Za-z0-9_.-]{1,100})\.git$`)
var localRegistry = regexp.MustCompile(`^https?://(localhost|127\.0\.0\.1|\[::1\])(:[0-9]{1,5})?$`)

func (p publication) validate(name string) error {
	if p.Name != name {
		return fmt.Errorf("registry returned %q for %q", p.Name, name)
	}
	match := githubRepository.FindStringSubmatch(p.Repository)
	owner, _, _ := strings.Cut(name, "/")
	if match == nil || !strings.EqualFold(match[1], owner) || match[2] == "." || match[2] == ".." {
		return fmt.Errorf("invalid GitHub repository for %s", name)
	}
	if !slices.Contains(p.Versions, p.Version) {
		return fmt.Errorf("registry version %q not published for %s", p.Version, name)
	}
	for _, v := range p.Versions {
		if v == "" || semver.Canonical(v) != v {
			return fmt.Errorf("invalid registry version %q for %s", v, name)
		}
	}
	if len(p.Commit) != 40 || !commitRE.MatchString(p.Commit) || p.Commit == strings.Repeat("0", 40) {
		return fmt.Errorf("invalid registry commit for %s", name)
	}
	return nil
}

func lookup(ctx context.Context, name string) (publication, error) {
	var p publication
	if !strings.Contains(name, "/") {
		return p, fmt.Errorf("usage: mojave add OWNER/PACKAGE or mojave add NAMESPACE REPOSITORY [REF]")
	}
	if _, err := identityNamespace(name); err != nil {
		return p, err
	}
	origin := "https://ghilang.org"
	if override := os.Getenv("MOJAVE_REGISTRY_URL"); override != "" {
		origin = strings.TrimSuffix(override, "/")
		if !localRegistry.MatchString(origin) {
			return p, fmt.Errorf("MOJAVE_REGISTRY_URL must be a loopback HTTP(S) origin")
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/v1/packages/"+name, nil)
	if err != nil {
		return p, err
	}
	req.Header.Set("Accept", "application/json")
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return p, fmt.Errorf("lookup %s: %w", name, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return p, fmt.Errorf("%s is not published (404). Supply the repository URL explicitly: mojave add %s REPOSITORY [REF]", name, name)
	case http.StatusOK:
	default:
		return p, fmt.Errorf("registry lookup for %s: HTTP %d", name, resp.StatusCode)
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return p, fmt.Errorf("read registry response for %s: %w", name, err)
	}
	if len(data) > limit {
		return p, fmt.Errorf("registry response for %s exceeds 1 MiB", name)
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("invalid registry response for %s: %w", name, err)
	}
	return p, p.validate(name)
}

// AddPublished resolves an owner/package through the Ghi registry and checks its Git tag.
func AddPublished(ctx context.Context, root, name string) error {
	p, err := lookup(ctx, name)
	if err != nil {
		return err
	}
	return add(ctx, root, name, Dependency{p.Repository, p.Version}, &p)
}
