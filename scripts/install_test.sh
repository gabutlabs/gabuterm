#!/bin/sh
set -eu

repo_dir=$(CDPATH= cd "$(dirname "$0")/.." && pwd)
tmp_root=$(mktemp -d "${TMPDIR:-/tmp}/gabuterm-install-test.XXXXXX")
trap 'rm -rf "$tmp_root"' 0
trap 'exit 1' HUP INT TERM

fake_bin="$tmp_root/fake-bin"
install_dir="$tmp_root/install"
absent_dir="$tmp_root/absent"
curl_log="$tmp_root/curl-url"
go_log="$tmp_root/go-args"
payload="$tmp_root/downloaded-binary"
standalone_installer="$tmp_root/install.sh"
mkdir -p "$fake_bin" "$install_dir"
cp "$repo_dir/install.sh" "$standalone_installer"
cat > "$payload" <<'BINARY'
#!/bin/sh
exit 0
BINARY
chmod +x "$payload"

cat > "$fake_bin/uname" <<'FAKE_UNAME'
#!/bin/sh
set -eu
case "$1" in
	-s) printf '%s\n' "${FAKE_UNAME_S:-Linux}" ;;
	-m) printf '%s\n' "${FAKE_UNAME_M:-x86_64}" ;;
	*) exit 1 ;;
esac
FAKE_UNAME
chmod +x "$fake_bin/uname"

cat > "$fake_bin/go" <<'FAKE_GO'
#!/bin/sh
set -eu
[ "${CGO_ENABLED-}" = 0 ] || exit 91
[ "$#" -eq 4 ] || exit 92
[ "$1" = build ] || exit 93
[ "$2" = -o ] || exit 94
[ "$4" = ./cmd ] || exit 95
[ "$(pwd)" = "$FAKE_GO_EXPECT_DIR" ] || exit 96
[ "${FAKE_GO_FAIL-}" != 1 ] || exit 1
printf '%s\n' "$4" > "$FAKE_GO_LOG"
cp "$FAKE_DOWNLOAD_FILE" "$3"
FAKE_GO
chmod +x "$fake_bin/go"

cat > "$fake_bin/curl" <<'FAKE_CURL'
#!/bin/sh
set -eu
[ "${FAKE_CURL_FAIL-}" != 1 ] || exit 22
output=
url=
while [ "$#" -gt 0 ]; do
	case "$1" in
		--retry) shift 2 ;;
		--output) output=$2; shift 2 ;;
		--fail|--location|--silent|--show-error) shift ;;
		*) url=$1; shift ;;
	esac
done
[ -n "$output" ] && [ -n "$url" ] || exit 23
printf '%s\n' "$url" > "$FAKE_CURL_LOG"
cp "$FAKE_DOWNLOAD_FILE" "$output"
FAKE_CURL
chmod +x "$fake_bin/curl"

INSTALL_DIR="$install_dir" FAKE_GO_EXPECT_DIR="$repo_dir" \
	FAKE_GO_LOG="$go_log" FAKE_DOWNLOAD_FILE="$payload" FAKE_CURL_LOG="$curl_log" \
	PATH="$fake_bin:$PATH" sh "$repo_dir/install.sh"
[ "$(cat "$go_log")" = './cmd' ]
[ ! -e "$curl_log" ]
[ -x "$install_dir/gabuterm" ]

printf '%s\n' 'older binary' > "$install_dir/gabuterm"
if INSTALL_DIR="$install_dir" FAKE_GO_EXPECT_DIR="$repo_dir" \
	FAKE_GO_LOG="$go_log" FAKE_DOWNLOAD_FILE="$payload" FAKE_GO_FAIL=1 \
	PATH="$fake_bin:$PATH" sh "$repo_dir/install.sh"; then
	printf '%s\n' 'expected the local build to fail when go build fails' >&2
	exit 1
fi
[ "$(cat "$install_dir/gabuterm")" = 'older binary' ]

INSTALL_DIR="$install_dir" GABUTERM_REPOSITORY=gabutlabs/gabuterm \
	FAKE_UNAME_S=Linux FAKE_UNAME_M=x86_64 \
	FAKE_DOWNLOAD_FILE="$payload" FAKE_CURL_LOG="$curl_log" PATH="$fake_bin:$PATH" \
	sh "$standalone_installer"
[ "$(cat "$curl_log")" = 'https://github.com/gabutlabs/gabuterm/releases/latest/download/gabuterm_linux_amd64' ]
[ -x "$install_dir/gabuterm" ]
"$install_dir/gabuterm"

INSTALL_DIR="$install_dir" GABUTERM_REPOSITORY=gabutlabs/gabuterm \
	FAKE_UNAME_S=Darwin FAKE_UNAME_M=arm64 \
	FAKE_DOWNLOAD_FILE="$payload" FAKE_CURL_LOG="$curl_log" PATH="$fake_bin:$PATH" \
	sh "$standalone_installer"
[ "$(cat "$curl_log")" = 'https://github.com/gabutlabs/gabuterm/releases/latest/download/gabuterm_darwin_arm64' ]

printf '%s\n' 'older binary' > "$install_dir/gabuterm"
if INSTALL_DIR="$install_dir" GABUTERM_REPOSITORY=gabutlabs/gabuterm \
	FAKE_UNAME_S=Linux FAKE_UNAME_M=x86_64 FAKE_CURL_FAIL=1 \
	FAKE_DOWNLOAD_FILE="$payload" FAKE_CURL_LOG="$curl_log" PATH="$fake_bin:$PATH" \
	sh "$standalone_installer"; then
	printf '%s\n' 'expected the installer to fail when the download fails' >&2
	exit 1
fi
[ "$(cat "$install_dir/gabuterm")" = 'older binary' ]

rm -f "$curl_log"
if INSTALL_DIR="$install_dir" GABUTERM_REPOSITORY=gabutlabs/gabuterm \
	FAKE_UNAME_S=FreeBSD FAKE_UNAME_M=x86_64 \
	FAKE_DOWNLOAD_FILE="$payload" FAKE_CURL_LOG="$curl_log" PATH="$fake_bin:$PATH" \
	sh "$standalone_installer"; then
	printf '%s\n' 'expected the installer to reject unsupported operating systems' >&2
	exit 1
fi
[ ! -e "$curl_log" ]

printf '%s\n' 'preserve me' > "$install_dir/neighbor.txt"
INSTALL_DIR="$install_dir" sh "$repo_dir/uninstall.sh"
[ ! -e "$install_dir/gabuterm" ]
[ "$(cat "$install_dir/neighbor.txt")" = 'preserve me' ]

INSTALL_DIR="$install_dir" sh "$repo_dir/uninstall.sh"
INSTALL_DIR="$absent_dir" sh "$repo_dir/uninstall.sh"
[ ! -e "$absent_dir" ]

printf '%s\n' 'install and uninstall cases passed'
