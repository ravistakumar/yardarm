#!/bin/sh
# Checks that examples/demo/transcript.txt is the demo's current output. It runs
# examples/demo/run.sh (which builds cfgcheck from this checkout) and compares its standard output
# with the transcript, byte for byte. CI runs it on Linux and macOS (`make demo-check`), so the demo
# must print the same on both. Adapted from throwline's scripts/demo-check.sh (same owner).
#
# When the demo changes on purpose, write the new transcript with:
#   bash examples/demo/run.sh > examples/demo/transcript.txt
set -eu

root=$(cd "$(dirname "$0")/.." && pwd -P)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/yardarm-demo-check.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM

# The transcript is written with nothing kept.
unset KEEP
bash "$root/examples/demo/run.sh" >"$tmp/out.txt" ||
	{ echo "FAILED: examples/demo/run.sh exited with status $?; run it to see why." >&2; exit 1; }

if ! diff -u "$root/examples/demo/transcript.txt" "$tmp/out.txt"; then
	echo "FAILED: the demo's output differs from examples/demo/transcript.txt (diff above)." >&2
	echo "If the change is wanted, run: bash examples/demo/run.sh > examples/demo/transcript.txt" >&2
	exit 1
fi
echo "demo: output matches examples/demo/transcript.txt"
