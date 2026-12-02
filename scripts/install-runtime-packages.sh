#!/bin/sh
# Run only in the pinned, disposable Docker runtime stage. Archive signatures
# remain mandatory; the historical snapshot's expired validity is intentional.
set -eu
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
inputs=${1:?runtime input directory required}
test "$(dpkg --print-architecture)" = amd64 || {
  echo 'No reviewed runtime package lock for this architecture.' >&2
  exit 1
}
rm -f /etc/apt/sources.list /etc/apt/sources.list.d/debian.sources
cp "$inputs/runtime-snapshot.list" /etc/apt/sources.list.d/atlas-snapshot.list
apt-get -o APT::Update::Error-Mode=any -o Acquire::Retries=1 update
set --
while IFS= read -r package; do
  test -n "$package"
  set -- "$@" "$package"
done < "$inputs/runtime-packages.amd64.lock"
apt-get install -y --download-only --no-install-recommends "$@"
actual=$(mktemp)
trap 'rm -f "$actual"' EXIT HUP INT TERM
for deb in /var/cache/apt/archives/*.deb; do
  printf '%s  ' "$(sha256sum "$deb" | cut -d' ' -f1)"
  dpkg-deb --show --showformat='${Package}=${Version}=${Architecture}\n' "$deb"
done | sort > "$actual"
cmp "$inputs/runtime-debs.amd64.sha256" "$actual"
apt-get install -y --no-install-recommends "$@"
dpkg-query -W -f='${binary:Package}=${Version}\n' | sort > "$actual"
cmp "$inputs/runtime-packages.amd64.lock" "$actual"
mkdir -p /usr/share/aether-atlas/release-inputs
cp "$inputs"/* /usr/share/aether-atlas/release-inputs/
rm -rf /var/lib/apt/lists/*
