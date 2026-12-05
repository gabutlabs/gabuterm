#!/bin/sh
set -eu

script_dir=$(CDPATH= cd "$(dirname "$0")" && pwd)
install_dir=${INSTALL_DIR:-"${HOME:?HOME must be set}/.local/bin"}
tmp_dir=$(mktemp -d "${TMPDIR:-/tmp}/gabuterm-install.XXXXXX")
trap 'rm -rf "$tmp_dir"' 0
trap 'exit 1' HUP INT TERM

if [ -f "$script_dir/go.mod" ] && [ -f "$script_dir/cmd/main.go" ]; then
	if ! command -v go >/dev/null 2>&1; then
		printf '%s\n' 'install.sh: Go is required to build gabuterm from this checkout' >&2
		exit 1
	fi
	(
		cd "$script_dir"
		CGO_ENABLED=0 go build -o "$tmp_dir/gabuterm" ./cmd
	)
else
	repository=${GABUTERM_REPOSITORY:-gabutlabs/gabuterm}

	case "$repository" in
		''|*[!A-Za-z0-9._/-]*|*/*/*|/*|*/)
			printf '%s\n' 'install.sh: GABUTERM_REPOSITORY must be owner/repository' >&2
			exit 1
			;;
	esac

	case $(uname -s) in
		Linux) goos=linux ;;
		Darwin) goos=darwin ;;
		*)
			printf '%s\n' 'install.sh: supported operating systems are Linux and macOS' >&2
			exit 1
			;;
	esac

	case $(uname -m) in
		x86_64|amd64) goarch=amd64 ;;
		aarch64|arm64) goarch=arm64 ;;
		*)
			printf 'install.sh: unsupported architecture: %s\n' "$(uname -m)" >&2
			exit 1
			;;
	esac

	if ! command -v curl >/dev/null 2>&1; then
		printf '%s\n' 'install.sh: curl is required to download gabuterm' >&2
		exit 1
	fi

	asset="gabuterm_${goos}_${goarch}"
	url="https://github.com/${repository}/releases/latest/download/${asset}"
	curl --fail --location --silent --show-error --retry 3 --output "$tmp_dir/gabuterm" "$url"
fi

if [ ! -s "$tmp_dir/gabuterm" ]; then
	printf '%s\n' 'install.sh: generated binary is empty' >&2
	exit 1
fi

chmod 0755 "$tmp_dir/gabuterm"
mkdir -p "$install_dir"
install -m 0755 "$tmp_dir/gabuterm" "$install_dir/gabuterm"
printf 'Installed gabuterm to %s/gabuterm\n' "$install_dir"
