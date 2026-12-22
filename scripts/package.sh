#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
dist="$PWD/dist"
mkdir -p "$dist"
staging=$(mktemp -d)
trap 'rm -rf "$staging"' EXIT

go mod download
licenses="$staging/licenses"
mkdir -p "$licenses"
find web/pdfjs -type f \( -name 'LICENSE*' -o -name 'NOTICE*' \) | while IFS= read -r source; do
  target="$licenses/${source#web/}"
  mkdir -p "$(dirname "$target")"
  cp "$source" "$target"
done

for module in github.com/mdp/qrterminal/v3 golang.org/x/sys golang.org/x/term rsc.io/qr; do
  module_dir=$(go list -m -f '{{.Dir}}' "$module")
  mkdir -p "$licenses/$module"
  cp "$module_dir/LICENSE" "$licenses/$module/"
  if [[ -f "$module_dir/PATENTS" ]]; then
    cp "$module_dir/PATENTS" "$licenses/$module/"
  fi
done

go_root=$(go env GOROOT)
go_license="$go_root/LICENSE"
if [[ ! -f "$go_license" ]]; then
  go_license="$go_root/../LICENSE"
fi
mkdir -p "$licenses/go"
cp "$go_license" "$licenses/go/LICENSE"
cp "$go_root/PATENTS" "$licenses/go/"

for platform in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/amd64; do
  os=${platform%/*}
  arch=${platform#*/}
  name="sofa-notes-$os-$arch"
  package="$staging/$name"
  mkdir -p "$package"
  cp -R "$licenses" "$package/"
  if [[ -f LICENSE ]]; then
    cp LICENSE "$package/"
  fi

  binary="sofa-notes"
  if [[ "$os" == windows ]]; then
    binary+=".exe"
  fi
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -o "$package/$binary" .
  if [[ "$os" == windows ]]; then
    archive="$name.zip"
    (cd "$staging" && zip -q -r "$archive" "$name")
  else
    archive="$name.tar.gz"
    COPYFILE_DISABLE=1 tar -czf "$staging/$archive" -C "$staging" "$name"
  fi
  mv "$staging/$archive" "$dist/"
  printf 'dist/%s\n' "$archive"
done
