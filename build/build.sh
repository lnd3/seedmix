#!/usr/bin/env bash
# Build seedmix into one .tar.gz per platform plus release.json, the
# shape hearth takes (hearth's README, "Publishing"; hearth D002).
# Modelled on persona's build/build.sh. This script only builds: no
# hashing, no signing, no upload. hearth-cinderapps does those: it
# checks out the pushed tag fresh and runs this script
# (`./release.sh publish seedmix vX.Y.Z` there).
#
#   build/build.sh [--snapshot] [OUT]
#
# OUT defaults to out/seedmix-<version>; hearth wants the folder named
# <product>-<version>. OUT must be new or empty; nothing in it is
# deleted. Without --snapshot it refuses anything but a clean tree at a
# vX.Y.Z tag. --snapshot builds whatever is checked out as
# v0.0.0-snapshot, which hearth refuses, as it should.
#
# Each archive holds one program, `seedmix` (cmd/seedmix: `seedmix
# sshkey`, `seedmix seed`), because hearth links one command per
# product. Both are terminal tools, so there's no desktop block and no
# icon, and the Windows exe is a console program.
#
# seedmix has no cgo, so every platform is a plain CGO_ENABLED=0 cross
# build. Reproducible: -trimpath, -buildid=, the commit's time
# (SOURCE_DATE_EPOCH) instead of the wall clock, and tar/gzip with fixed
# order, owners and mtimes. The same commit rebuilds to the same bytes
# with the same Go version. `source` (and `creator`) are added to
# release.json by hearth-cinderapps, from its products.conf.
set -euo pipefail

snapshot=0 out=
for a in "$@"; do
  case "$a" in
    --snapshot) snapshot=1 ;;
    -*) echo "unknown option $a" >&2; exit 2 ;;
    *) out=$a ;;
  esac
done

cd "$(dirname "$0")/.."
commit=$(git rev-parse HEAD)
export SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)

if [ $snapshot = 1 ]; then
  version=v0.0.0-snapshot
else
  if [ -n "$(git status --porcelain --ignore-submodules=none --untracked-files=no)" ]; then
    echo "the tree isn't clean; commit first (or use --snapshot)" >&2; exit 1
  fi
  version=$(git describe --tags --exact-match --match 'v[0-9]*' 2>/dev/null || true)
  if ! [[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "HEAD needs a vX.Y.Z tag (found '${version}'); or use --snapshot" >&2; exit 1
  fi
fi

product=seedmix bin=seedmix
[ -n "$out" ] || out=out/$product-$version
if [ "$(basename "$out")" != "$product-$version" ]; then
  echo "note: hearth wants the folder named $product-$version" >&2
fi
# hearth's nine platforms (hearth D002 decision 16).
platforms=(linux-amd64 linux-arm64 linux-arm linux-386
           darwin-amd64 darwin-arm64
           windows-amd64 windows-arm64 windows-386)
if [ -n "${PLATFORMS:-}" ]; then
  [ $snapshot = 1 ] || { echo "PLATFORMS is for snapshots only" >&2; exit 1; }
  read -ra platforms <<< "$PLATFORMS"
fi

mkdir -p "$out"
if [ -n "$(ls -A "$out")" ]; then
  echo "$out isn't empty; remove it yourself or pick another directory" >&2; exit 1
fi
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

files=()
for p in "${platforms[@]}"; do
  goos=${p%-*} goarch=${p#*-}
  exe=$bin; [ $goos = windows ] && exe=$bin.exe
  env=(GOOS=$goos GOARCH=$goarch CGO_ENABLED=0)
  [ $goarch = arm ] && env+=(GOARM=6) # Raspberry Pi Zero/1 and up, as persona
  mkdir -p "$work/$p"
  env "${env[@]}" go build -trimpath -buildvcs=false \
      -ldflags "-s -w -buildid= -X main.version=$version" -o "$work/$p/$exe" ./cmd/seedmix
  chmod 0755 "$work/$p/$exe"
  touch -d "@$SOURCE_DATE_EPOCH" "$work/$p/$exe"
  # The release notes ship in every archive, next to the program.
  install -m 0644 RELEASES.md "$work/$p/RELEASES.md"
  touch -d "@$SOURCE_DATE_EPOCH" "$work/$p/RELEASES.md"
  name=$product-$p.tar.gz
  tar -C "$work/$p" --sort=name --owner=0 --group=0 --numeric-owner \
      --mtime="@$SOURCE_DATE_EPOCH" --format=gnu -cf - "$exe" RELEASES.md | gzip -n -9 > "$out/$name"
  files+=("$p" "$name")
  echo "built $p" >&2
done

{
  printf '{\n  "product": "%s",\n  "version": "%s",\n  "commit": "%s",\n  "bin": "%s",\n  "files": [\n' \
    "$product" "$version" "$commit" "$bin"
  for ((i = 0; i < ${#files[@]}; i += 2)); do
    sep=,; [ $((i + 2)) = ${#files[@]} ] && sep=
    printf '    {"platform": "%s", "name": "%s"}%s\n' "${files[i]}" "${files[i+1]}" "$sep"
  done
  printf '  ],\n'
  printf '  "summary": "SSH keys, server seeds and random hex strings from the OS'"'"'s randomness mixed with your own typing or mouse movement."\n'
  printf '}\n'
} > "$out/release.json"
echo "wrote $out/release.json ($version)" >&2
