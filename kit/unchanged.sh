#!/bin/sh
# Is this copy of the kit still the kit? A change made in a copy would be gone with the next one, and no
# other app would have it. Each app's checks run `sh kit/unchanged.sh`; scripts/kit.sh of eigen-crm notes
# with `note` what it brought.
set -eu
cd "$(dirname "$0")/.."
sum=$(git ls-files -co --exclude-standard -- kit | grep -vx -e kit/VERSION -e kit/SUM | sort -u | git hash-object --stdin-paths | git hash-object --stdin)
[ "${1:-}" != note ] || { echo "$sum" > kit/SUM; exit 0; }
[ "$sum" = "$(cat kit/SUM)" ] || {
  echo "kit/ was changed here, but it is a copy. Make the change in eigen-crm and bring it over with its scripts/kit.sh." >&2
  exit 1
}
