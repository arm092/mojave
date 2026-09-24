# Mojave

Mojave installs Git distributed Ghi libraries and native Go modules from a reproducible lock file.

## Requirements

- Git
- Go 1.26 for building Mojave or a compatible Go 1.26 toolchain at runtime

Mojave can use a compatible Go executable from `PATH`, `MOJAVE_GO`, or the legacy `GHI_GO` override. If none is available, it downloads an official Go archive and verifies its SHA-256 checksum before use.

## Install

Download the archive for your platform from the [GitHub releases](https://github.com/arm092/mojave/releases), verify its checksum against `SHA256SUMS`, and place the `mojave` executable on your `PATH`.

## Use

Run these commands from your Ghi project directory. `add` creates `mojave.json` and `mojave.lock` if they do not exist.

```text
mojave add arm092/migrations https://github.com/arm092/ghi-migrations.git v0.2.0
mojave add go:modernc.org/sqlite@v1.59.0
mojave install
mojave update
mojave remove arm092/migrations
mojave version
```

`add` pins the selected Git commit and checksums. `install` replays the lock and does not follow a moved tag or branch. `update` explicitly resolves refs again. Git libraries can declare transitive Ghi and Go dependencies in their own `mojave.json`.

The dependency key `owner/package` maps to the Ghi namespace `owner.package`. Mojave stores the exact key in the lock, installs source under `.ghi/packages/owner.package`, and rejects ambiguous or unsafe names. Existing dotted namespace keys and version 1 manifests and locks remain supported.

Mojave exports its Go API at `github.com/arm092/mojave/pkg/mojave`: `Add`, `Remove`, `Install`, `Update`, `AddGo`, `RemoveGo`, `SourceRoots`, and `GoModuleFiles`.

## License

MIT. See [LICENSE](LICENSE).
