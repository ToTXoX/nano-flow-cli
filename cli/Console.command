#!/bin/sh
dir="$(cd "$(dirname "$0")" && pwd)" || exit 1
exe="$dir/flow"
if [ -f "$dir/.nano-flow" ]; then exe="$dir/bin/flow"; fi
exec "$exe" web
