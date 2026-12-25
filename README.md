# AnythingHQ plugins

Official plugins for AnythingHQ.

| Plugin | What it is |
| --- | --- |
| `plugins/cli` | The `anythinghq` command and the Command Line plugin that installs it. [Manual](plugins/cli/docs/cli.md). |

## Building the command

    cd plugins/cli
    go vet ./... && go test -race ./...
    ./build.sh ../../dist

`build.sh` writes, for macOS arm64, Linux x64 and Linux arm64, a plugin folder archive and a standalone archive,
plus `install.sh` and `SHA256SUMS`.

## Releasing

Push a tag `cli-v<version>` that matches `plugins/cli/plugin.json`. The Release workflow tests, builds and attaches the
files to a release of the same name. AnythingHQ pins each file by SHA-256 in `apps/browser/official-plugins.json`:
after the release exists, run `python3 scripts/release/official-plugins.py pin cli <version>` in the browser repository.
