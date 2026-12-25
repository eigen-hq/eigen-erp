#!/bin/sh
# Writes one invoice of every kind and holds it against the official rules of EN 16931 and XRechnung,
# with the open Mustang validator (Apache-2.0). It only runs here, nothing of it ships.
set -eu
cd "$(dirname "$0")/.."
version=2.27.0
sum=b1e6b4acc5ff0ea9458d3c57f21291f2614560a10e9ac9bb47df826b5b7641b0
jar=${MUSTANG:-${TMPDIR:-/tmp}/mustang-$version.jar}
[ -f "$jar" ] || curl -fsSL -o "$jar" "https://repo1.maven.org/maven2/org/mustangproject/Mustang-CLI/$version/Mustang-CLI-$version.jar"
echo "$sum  $jar" | sha256sum -c --quiet
out=$(mktemp -d)
trap 'rm -r "$out"' EXIT
OUT=$out go test -count=1 ./internal/einvoice ./internal/paper >/dev/null
for other in quote order delivery reminder friendly "Reisekosten 12" "Angaben zur Bewirtung" "hours days" "hours names"; do rm -f "$out/$other.pdf"; done # no invoices, so without data inside
java -Xmx2g -jar "$jar" --action validateExpectValid -d "$out" >"$out/log" 2>&1 || { grep -v '^[0-9:., ]*\[' "$out/log" | tail -40; exit 1; }
echo "$(find "$out" -name '*.xml' | wc -l) e-invoices and $(find "$out" -name '*.pdf' | wc -l) PDFs are valid"
