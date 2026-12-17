#!/bin/sh
# Installs or updates self-hosted Sesame on a Debian or Ubuntu server, then runs `sesame setup`, which sets up
# PostgreSQL, HTTPS with Caddy and a systemd service. Run it again to update; .env and storage are kept.
#
#   curl -fsSL https://raw.githubusercontent.com/lcodes-dev/sesamemail.app/main/deploy/install.sh | sudo sh -s -- --domain mail.example.com
#
# SESAME_VERSION picks a release, such as v1.2.0 (default: the latest). SESAME_DIR picks the folder (default: /opt/sesame).
set -eu

repo=lcodes-dev/sesamemail.app
dir=${SESAME_DIR:-/opt/sesame}
version=${SESAME_VERSION:-latest}

if [ "$(id -u)" -ne 0 ]; then
    echo "Run this as root, for example: curl -fsSL ... | sudo sh" >&2
    exit 1
fi

case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *)
        echo "Sesame runs on amd64 and arm64 servers, not $(uname -m)." >&2
        exit 1
        ;;
esac

if [ "$version" = latest ]; then
    base="https://github.com/$repo/releases/latest/download"
else
    base="https://github.com/$repo/releases/download/$version"
fi
archive="sesame-linux-$arch.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading Sesame ($version, $arch)..."
curl -fsSL "$base/$archive" -o "$tmp/$archive"
curl -fsSL "$base/SHA256SUMS" -o "$tmp/SHA256SUMS"
(cd "$tmp" && grep " $archive\$" SHA256SUMS | sha256sum -c - >/dev/null)
tar -xzf "$tmp/$archive" -C "$tmp"

mkdir -p "$dir"
cp -R -n "$tmp/sesame/storage" "$dir/" 2>/dev/null || cp -R "$tmp/sesame/storage" "$dir/"
cp "$tmp/sesame/sesame" "$dir/sesame.new"
mv -f "$dir/sesame.new" "$dir/sesame"
rm -rf "$dir/public.new"
cp -R "$tmp/sesame/public" "$dir/public.new"
rm -rf "$dir/public"
mv "$dir/public.new" "$dir/public"

cd "$dir"
if (: </dev/tty) 2>/dev/null; then
    exec ./sesame setup "$@" </dev/tty
fi
exec ./sesame setup --no-interaction "$@"
