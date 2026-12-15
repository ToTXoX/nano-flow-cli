#!/bin/sh
dir="$(cd "$(dirname "$0")" && pwd)" || exit 1
cd "$HOME" || exit 1
exe="$dir/flow"
if [ -f "$dir/.nano-flow" ]; then exe="$dir/bin/flow"; fi
printf '卸载当前用户的 Nano Flow 并保留图片？[y/N] '
read -r reply || exit 1
case "$reply" in
    y|Y) exec "$exe" uninstall ;;
esac
