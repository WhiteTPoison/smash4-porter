#!/usr/bin/env bash
# build/package.sh <windows|linux|darwin> <amd64|arm64> [version]
# Builds the program and packs it with the licenses of everything linked into it.
set -euo pipefail
cd "$(dirname "$0")/.."

os=$1 arch=$2 version=${3:-0.0.0}
export GOOS=$os GOARCH=$arch CGO_ENABLED=0
name=smash4porter-$os-$arch
[ "$os" = darwin ] && name=smash4porter-macos-$arch
dir=dist/$name
rm -rf "$dir"
mkdir -p "$dir/licenses"

exe=$dir/smash4porter flags="-s -w"
case $os in
windows)
	exe=$dir/smash4porter.exe
	flags="$flags -H windowsgui"
	;;
darwin)
	app="$dir/Smash 4 Porter.app/Contents"
	mkdir -p "$app/MacOS" "$app/Resources"
	exe=$app/MacOS/smash4porter
	cp assets/logo.icns "$app/Resources/"
	sed "s/VERSION/$version/g" build/Info.plist > "$app/Info.plist"
	;;
esac
go build -trimpath -ldflags "$flags" -o "$exe" ./cmd/smash4porter

# the pictures are only in the repository
sed -E '/^(<img|!\[)/d' README.md > "$dir/README.md"
cp CHANGELOG.md "$dir/"
cp licenses/* "$dir/licenses/"
goroot=$(go env GOROOT)
cp "${goroot//\\//}/LICENSE" "$dir/licenses/go.txt"
go list -deps -f '{{with .Module}}{{if .Version}}{{.Path}}|{{.Dir}}{{end}}{{end}}' ./cmd/smash4porter | sort -u |
while IFS='|' read -r mod path; do
	for f in "${path//\\//}"/{LICENSE,LICENCE,COPYING,NOTICE}*; do
		[ -f "$f" ] && install -m 644 "$f" "$dir/licenses/${mod//\//_}-$(basename "$f").txt"
	done
	true
done

cd dist
case $os in
windows)
	rm -f "$name.zip"
	if command -v 7z > /dev/null; then
		7z a -bso0 "$name.zip" "$name"
	else
		powershell -NoProfile -Command "Compress-Archive '$name' '$name.zip'"
	fi
	;;
darwin)
	if command -v codesign > /dev/null; then
		codesign --force --sign - "$name/Smash 4 Porter.app"
	fi
	tar -czf "$name.tar.gz" "$name"
	;;
linux)
	cp ../assets/logo.png "$name/"
	tar -czf "$name.tar.gz" "$name"
	;;
esac
