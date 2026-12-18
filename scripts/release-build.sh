#!/usr/bin/env bash
# Builds every release archive and SHA256SUMS into dist/. Used by the release workflow, and by hand if that is ever down.
#   scripts/release-build.sh v0.1.0
set -eu
tag="${1:?usage: scripts/release-build.sh v0.1.0}"
case "$tag" in v[0-9]*) ;; *) echo "The tag must look like v0.1.0" >&2; exit 2 ;; esac
cd "$(git rev-parse --show-toplevel)"
rm -rf dist; mkdir dist
for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64; do
  os="${target%/*}"; arch="${target#*/}"
  work="$(mktemp -d)"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X github.com/theappfoundryco/catalyst/internal/version.Version=${tag#v}" -o "$work/catalyst" ./cmd/catalyst
  cp LICENSE README.md "$work/"
  files=(catalyst LICENSE README.md)
  # The desktop Kit is built on a Mac (scripts/build-desk.sh) and rides along in both Mac archives. The release
  # workflow sets NEED_DESK, so a release can never go out without it; a build by hand only warns.
  if [ "$os" = darwin ]; then
    if [ -d ".cache/desk/Catalyst Kit.app" ]; then
      cp -R ".cache/desk/Catalyst Kit.app" "$work/"
      files+=("Catalyst Kit.app")
    elif [ -n "${NEED_DESK:-}" ]; then
      echo "The desktop Kit was not built (.cache/desk/Catalyst Kit.app)" >&2; exit 1
    else
      echo "Note: the Mac archives have no desktop Kit. Run make desk first to include it." >&2
    fi
  fi
  tar -C "$work" -czf "dist/catalyst_${os}_${arch}.tar.gz" "${files[@]}"
  rm -rf "$work"
done
cd dist
if command -v sha256sum >/dev/null 2>&1; then sha256sum ./*.tar.gz | sed 's# \./# #' > SHA256SUMS
else shasum -a 256 ./*.tar.gz | sed 's# \./# #' > SHA256SUMS; fi
cat SHA256SUMS
