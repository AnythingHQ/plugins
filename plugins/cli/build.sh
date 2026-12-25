#!/bin/sh
# Builds the release files of the anythinghq command into <out dir>: for each of macos-arm64, linux-x64 and linux-arm64 a
# plugin folder archive (cli-plugin-<version>-<platform>.tar.gz) and a standalone archive
# (anythinghq-cli-<version>-<platform>.tar.gz), plus install.sh and SHA256SUMS.
#
#   build.sh <out dir>
#
# The version comes from plugin.json. Needs go and tar, and runs on macOS or Linux.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
out=${1:?usage: build.sh <out dir>}
version=$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' "$here/plugin.json" | head -n 1)
[ -n "$version" ] || { echo "no version in plugin.json" >&2; exit 1; }
rm -rf "$out"
mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export COPYFILE_DISABLE=1 CGO_ENABLED=0

pack() {
  tar -czf "$2" -C "$1" "$3"
}

for target in macos-arm64:darwin:arm64 linux-x64:linux:amd64 linux-arm64:linux:arm64; do
  platform=${target%%:*}
  rest=${target#*:}
  goos=${rest%%:*}
  goarch=${rest#*:}
  binary="$work/$platform/anythinghq"
  mkdir -p "$work/$platform"
  (cd "$here" && GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$binary" .)

  folder="$work/plugin-$platform"
  mkdir -p "$folder/cli/bin"
  cp "$here/plugin.json" "$folder/cli/plugin.json"
  cp "$binary" "$folder/cli/bin/anythinghq"
  chmod 755 "$folder/cli/bin/anythinghq"
  pack "$folder" "$out/cli-plugin-$version-$platform.tar.gz" cli

  standalone="$work/standalone-$platform"
  mkdir -p "$standalone/anythinghq-cli-$version/bin"
  cp "$binary" "$standalone/anythinghq-cli-$version/bin/anythinghq"
  chmod 755 "$standalone/anythinghq-cli-$version/bin/anythinghq"
  pack "$standalone" "$out/anythinghq-cli-$version-$platform.tar.gz" "anythinghq-cli-$version"
done

cp "$here/install.sh" "$out/install.sh"
chmod 755 "$out/install.sh"
(cd "$out" && if command -v sha256sum >/dev/null 2>&1; then sha256sum *; else shasum -a 256 *; fi > "$work/SHA256SUMS" && mv "$work/SHA256SUMS" SHA256SUMS)
echo "built $version into $out"
