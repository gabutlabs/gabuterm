#!/bin/sh
set -eu

install_dir=${INSTALL_DIR:-"${HOME:?HOME must be set}/.local/bin"}
binary="$install_dir/gabuterm"

if [ -f "$binary" ] || [ -L "$binary" ]; then
	rm -f "$binary"
	printf 'Removed %s\n' "$binary"
else
	printf 'gabuterm is not installed in %s\n' "$install_dir"
fi
