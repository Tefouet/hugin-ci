#!/bin/sh
# Installs the hugin-ci binary for macOS and Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.sh | sh
#
# It downloads the archive of the latest release, checks it against the
# release's checksums.txt, and puts hugin-ci in ~/.local/bin. It needs no
# sudo and does not touch your Git configuration: run `hugin-ci install`
# yourself afterwards.
#
# Environment:
#   HUGIN_CI_VERSION      version to install, e.g. 0.3.0 (default: latest)
#   HUGIN_CI_INSTALL_DIR  where to put the binary (default: ~/.local/bin)
#   HUGIN_CI_BASE_URL     where releases are downloaded from
#   HUGIN_CI_LATEST_URL   the page that redirects to the latest release
set -eu

repo="https://github.com/Tefouet/hugin-ci/releases"
base_url="${HUGIN_CI_BASE_URL:-$repo/download}"
latest_url="${HUGIN_CI_LATEST_URL:-$repo/latest}"
install_dir="${HUGIN_CI_INSTALL_DIR:-$HOME/.local/bin}"

fail() {
	echo "hugin-ci: $*" >&2
	exit 1
}

command -v curl >/dev/null 2>&1 || fail "curl is needed to download hugin-ci."

case "$(uname -s)" in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) fail "this script supports macOS and Linux. On Windows, use install.ps1." ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "no build for the $(uname -m) architecture." ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
	sha256() { sha256sum "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null 2>&1; then
	sha256() { shasum -a 256 "$1" | awk '{print $1}'; }
else
	fail "sha256sum or shasum is needed to check the download."
fi

version="${HUGIN_CI_VERSION:-}"
if [ -z "$version" ]; then
	# The latest-release page redirects to .../tag/vX.Y.Z when a release
	# exists, and elsewhere (or to a 404, curl exit 22) when there is none.
	status=0
	final=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$latest_url" 2>/dev/null) || status=$?
	case "$status:$final" in
	0:*/tag/v*) version="${final##*/tag/v}" ;;
	0:* | 22:*) fail "no release published yet. See $repo" ;;
	*) fail "could not reach $latest_url (curl exit $status). Check your network or proxy, or set HUGIN_CI_VERSION." ;;
	esac
fi
version="${version#v}"

archive="hugin-ci_${version}_${os}_${arch}.tar.gz"
url="$base_url/v$version"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/hugin-ci.XXXXXX")
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Downloading hugin-ci $version for $os/$arch"
curl -fsSL -o "$tmp/$archive" "$url/$archive" || fail "could not download $url/$archive"
curl -fsSL -o "$tmp/checksums.txt" "$url/checksums.txt" || fail "could not download $url/checksums.txt"

want=$(awk -v name="$archive" '$2 == name {print $1}' "$tmp/checksums.txt")
[ -n "$want" ] || fail "checksums.txt has no entry for $archive"
got=$(sha256 "$tmp/$archive")
[ "$want" = "$got" ] || fail "checksum mismatch for $archive: nothing was installed."

tar -xzf "$tmp/$archive" -C "$tmp" hugin-ci
mkdir -p "$install_dir"
chmod 755 "$tmp/hugin-ci"
mv "$tmp/hugin-ci" "$install_dir/hugin-ci"

echo "Installed $install_dir/hugin-ci"
case ":$PATH:" in
*":$install_dir:"*) ;;
*) echo "Note: $install_dir is not on your PATH. Add it to your shell profile." ;;
esac
cat <<EOF

Next, turn on the hooks and check the setup:
  hugin-ci install
  hugin-ci doctor
EOF
