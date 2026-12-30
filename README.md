# Mojave

Mojave installs Git distributed Ghi libraries and native Go modules from a reproducible lock file.

## Requirements

- Git
- Go 1.26 for building Mojave or a compatible Go 1.26 toolchain at runtime

Mojave can use a compatible Go executable from `PATH`, `MOJAVE_GO`, or the legacy `GHI_GO` override. If none is available, it downloads an official Go archive and verifies its SHA-256 checksum before use.

## Install

Download the archive for your platform from the [GitHub releases](https://github.com/arm092/mojave/releases), verify its checksum against `SHA256SUMS`, and place the `mojave` executable on your `PATH`.

## Use

Run these commands from your Ghi project directory. The first two lines show alternative ways to add the same example library. `add` creates `mojave.json` and `mojave.lock` if they do not exist.

```text
mojave add acme/http
mojave add acme/http https://github.com/example-team/ghi-http.git v1.0.0
mojave add go:modernc.org/sqlite@v1.59.0
mojave install
mojave update
mojave remove acme/http
mojave version
```

`add` pins the selected Git commit and checksums. `install` replays the lock and does not follow a moved tag or branch. `update` explicitly resolves refs again. Git libraries can declare transitive Ghi and Go dependencies in their own `mojave.json`.

The dependency key `owner/package` maps to the Ghi namespace `owner.package`. Mojave stores the exact key in the lock, installs source under `.ghi/packages/owner.package`, and rejects ambiguous or unsafe names. Explicit Git dependencies can also use dotted namespace keys.

Mojave exports its Go API at `github.com/arm092/mojave/pkg/mojave`: `AddPublished`, `Add`, `Remove`, `Install`, `Update`, `AddGo`, `RemoveGo`, `SourceRoots`, and `GoModuleFiles`.

## Required library name in Mojave 1.0

Every Ghi library must commit a `mojave.json` at the root of the repository before tagging a release. For example, a library using the namespace `acme.http` declares its package name as follows.

```json
{
  "version": 1,
  "name": "acme/http",
  "dependencies": {}
}
```

The integer `version` is the manifest format. The Git tag identifies the library release. The registry maps the unique package name to its repository URL. Mojave compares the requested name with both the registry response and the manifest at the selected commit. Matching is case-sensitive. An explicit dotted dependency key such as `acme.http` can also reference `acme/http`.

This is a breaking change for direct and transitive libraries, including explicit Git URLs and cached or locked installs. A missing manifest, empty name or mismatched name fails installation. A standalone application can still start with `mojave add` and no name. If you distribute it as a library, give it a name first. Native Go modules keep their existing naming rules.

To migrate, publish a new tag with the correct name, starting with leaf dependencies. Update registry entries and consumer refs to use those tags, then regenerate affected locks with `mojave update`. Keep existing tags intact. Older Mojave clients reject the new field, so upgrade the CLI and any compiler embedding Mojave before using named libraries.

## Published packages

Short installs require a running registry. You can configure a local instance as shown below.

`mojave add OWNER/PACKAGE` requests `GET https://ghilang.org/api/v1/packages/OWNER/PACKAGE`. A 404 means the package is unpublished. Mojave never guesses a repository. Use `mojave add OWNER/PACKAGE REPOSITORY [REF]` or `mojave add NAMESPACE REPOSITORY [REF]` for any Git library, including private libraries. Both explicit forms bypass the registry.

The response must match the requested identity and supply an HTTPS GitHub URL of the form `https://github.com/GITHUB_OWNER/REPO.git`. The package namespace is independent of the GitHub owner. For example, `acme/http` can point to `https://github.com/example-team/ghi-http.git`. The selected version must appear in the list of canonical v-prefixed semantic versions. Mojave checks the Git tag against the published 40-character lowercase commit SHA before extracting the package.

The manifest records the repository and version tag. The lock records the commit and integrity hash. Neither `install` nor `update` queries the registry. Repeat the short add command to select a newly published version.

### Local integration check

With a local registry entry for the example package and an accessible Git tag containing its named manifest, run the following in an empty project using a newly built Mojave binary. Replace the sample port with the site's port. The override accepts only loopback HTTP(S) origins.

```powershell
$env:MOJAVE_REGISTRY_URL = 'http://127.0.0.1:8787'
try {
    mojave add acme/http
} finally {
    Remove-Item Env:MOJAVE_REGISTRY_URL
}
Get-Content mojave.lock
mojave install
```

Compare the lock commit with the API response. For an offline registry test using a mock API and a local Git fixture, run `go test ./cmd/mojave ./pkg/mojave -run 'ShortAdd|Publication|Published'` in the Mojave repository.

## License

MIT. See [LICENSE](LICENSE).
