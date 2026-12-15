# SPDX-License-Identifier: GPL-3.0-or-later
#
# Installs the pinned Node LTS into ROOT/.tools/node (S1829), so node-gated tests
# run in ork's round check, slice check and role sandboxes. Run it once:
#
#   sh scripts/install-node.sh [ROOT]
#
# ROOT defaults to the repository that holds this script. The script writes only
# under ROOT/.tools, never uses sudo, and refuses any platform not listed below.
# It replaces an older ROOT/.tools/node when one exists.

set -eu

NODE_VERSION=v26.15.0
NODE_SHA256_DARWIN_ARM64=6de622de10ad1bd66a25d6d5d9cef09aafc9b9985a79e83dfa0d52f0c93be406
NODE_SHA256_LINUX_X64=a531f5c08156828506cb0db029ef0ed4c4411482a2961763bcb1408ff2dbc0c0

script_dir=$(dirname -- "$0")
ROOT=${1:-$(cd -- "$script_dir/.." && pwd)}

case "$(uname -s)/$(uname -m)" in
Darwin/arm64) platform=darwin-arm64; expected=$NODE_SHA256_DARWIN_ARM64 ;;
Linux/x86_64) platform=linux-x64; expected=$NODE_SHA256_LINUX_X64 ;;
*)
	echo "install-node: unsupported platform $(uname -s)/$(uname -m); supported: Darwin/arm64, Linux/x86_64" >&2
	exit 1
	;;
esac

name=node-$NODE_VERSION-$platform
url=https://nodejs.org/dist/$NODE_VERSION/$name.tar.gz
tools=$ROOT/.tools
work=$tools/node.tmp
archive=$work/$name.tar.gz

rm -rf -- "$work"
mkdir -p -- "$work"

curl --proto '=https' --tlsv1.2 -fsSL -o "$archive" "$url"

if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$archive")
else
	actual=$(shasum -a 256 "$archive")
fi
actual=${actual%% *}
if [ "$actual" != "$expected" ]; then
	rm -rf -- "$work"
	echo "install-node: SHA-256 of $name.tar.gz is $actual, want $expected; nothing installed" >&2
	exit 1
fi

tar -xzf "$archive" -C "$work"
rm -rf -- "$tools/node"
mv -- "$work/$name" "$tools/node"
rm -rf -- "$work"

echo "installed $NODE_VERSION for $platform into $tools/node"
