#!/bin/sh
# Brings the shared kit into another app: scripts/kit.sh <path to that app>.
# The copy is never changed there. A wish for the kit is a change here.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
to=${1:?"the folder of the app"}
[ -d "$to/.git" ] || { echo "$to is no repository" >&2; exit 1; }
[ -z "$(git -C "$here" status --porcelain kit)" ] || { echo "commit the kit first" >&2; exit 1; }
rm -rf "$to/kit"
mkdir -p "$to/kit"
git -C "$here" archive HEAD kit | tar -x -C "$to"
git -C "$here" log -1 --format=%H -- kit > "$to/kit/VERSION"
echo "kit $(cut -c1-8 "$to/kit/VERSION") is in $to/kit"
