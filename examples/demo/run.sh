#!/usr/bin/env bash
# yardarm demo: what an agent sees from a command-line tool built with the kit.
#
# Run from anywhere inside the yardarm checkout:
#
#     bash examples/demo/run.sh      (or: make demo)
#
# Needs Go. It builds cfgcheck (the example tool) from this checkout, works in a temporary directory,
# and deletes it at the end unless KEEP=1. Nothing outside that directory is touched. The output must
# stay the same as transcript.txt on macOS and Linux; scripts/demo-check.sh checks that, so run it
# after any change here and write the new output to transcript.txt.
#
# Every step runs live. Adapted from throwline's examples/demo/run.sh (same owner).
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/yardarm-demo.XXXXXX")
if [[ "${KEEP:-}" == 1 ]]; then
	trap 'echo; echo "Demo directory kept at: $work"' EXIT
else
	trap 'rm -rf "$work"' EXIT
fi

if [[ -t 1 ]]; then
	say() { printf '\n\033[1m%s\033[0m\n' "$*"; }
else
	say() { printf '\n%s\n' "$*"; }
fi
note() { printf '%s\n' "$*"; }
show() { printf '\n$ %s\n' "$*"; }

# run CMD...: runs a command with its stderr on stdout, so the transcript keeps both in order, then
# prints its exit status.
run() {
	set +e
	"$@" 2>&1
	local code=$?
	set -e
	note "(exit $code)"
}

# Plain, untranslated messages; the local Go toolchain only; no flags from the caller.
export LC_ALL=C LANG=C
export GOTOOLCHAIN=local GOFLAGS=

# Built with -trimpath and no VCS stamp, so its version reads the same on every commit and system.
(cd "$root" && go build -trimpath -buildvcs=false -o "$work/bin/cfgcheck" ./examples/cfgcheck)
cfgcheck() { "$work/bin/cfgcheck" "$@"; }

# The "before" tool: the same two flags declared with the standard flag package and its defaults,
# as most Go tools ship. Standard library only, its own module.
mkdir -p "$work/before"
cat >"$work/before/go.mod" <<'EOF'
module example.com/before

go 1.21
EOF
cat >"$work/before/main.go" <<'EOF'
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	fs.Bool("json", false, "print the report as JSON")
	fs.Int("max-bytes", 1048576, "read at most `N` bytes of each file")
	fs.Parse(os.Args[2:])
	fmt.Println("checked", fs.NArg(), "file(s)")
}
EOF
(cd "$work/before" && go build -o "$work/bin/stdcheck" .)
stdcheck() { "$work/bin/stdcheck" "$@"; }

# The config the agent works on: one key is misspelt.
cd "$work"
cat >app.conf <<'EOF'
# the service's settings
[server]
host = "example.com"
prot = 8080

[log]
level = "info"
EOF

say "Step 1: a slip on the command line"
note "Before: a tool whose flags use the standard flag package's defaults."
show "stdcheck check --jsno app.conf"
run stdcheck check --jsno app.conf
note "After: cfgcheck, built with yardarm."
show "cfgcheck check --jsno app.conf"
run cfgcheck check --jsno app.conf

say "Step 2: the same slip, with --json beside it"
note "The run still answers in JSON. write is the literal to type; place.arg is where."
show "cfgcheck check --jsno --json app.conf"
run cfgcheck check --jsno --json app.conf

say "Step 3: a slip in the file"
show "cat app.conf"
cat app.conf
show "cfgcheck check app.conf"
run cfgcheck check app.conf

say "Step 4: the fix"
note "An agent that reads JSON takes the place and the write value:"
show "cfgcheck check --json app.conf | grep -E '\"(line|column|length|write)\"'"
set +e
cfgcheck check --json app.conf >report.json
set -e
grep -E '"(line|column|length|write)"' report.json
# The first finding's place and write value, read from the report.
field() { sed -n "s/^ *\"$1\": \"\{0,1\}\([^\",]*\)\"\{0,1\},\{0,1\}\$/\1/p" report.json | head -n 1; }
line=$(field line) col=$(field column) len=$(field length) write=$(field write)
note "It writes $write over the $len bytes at line $line, column $col:"
show "awk -v l=$line -v c=$col -v n=$len -v w=$write 'NR == l { \$0 = substr(\$0, 1, c - 1) w substr(\$0, c + n) } 1' app.conf > fixed.conf && mv fixed.conf app.conf"
awk -v l="$line" -v c="$col" -v n="$len" -v w="$write" \
	'NR == l { $0 = substr($0, 1, c - 1) w substr($0, c + n) } 1' app.conf >fixed.conf && mv fixed.conf app.conf
show "cfgcheck check app.conf"
run cfgcheck check app.conf

say "Step 5: a limit"
note "A limit too small to read the whole file: cfgcheck cannot tell, and says so."
show "cfgcheck check --max-bytes 30 app.conf"
run cfgcheck check --max-bytes 30 app.conf

say "Step 6: the codes page"
note "In the checkout, every code has an entry in a page generated from the source:"
show "grep -F '[unknown-key](' examples/cfgcheck/docs/codes.md"
(cd "$root" && grep -F '[unknown-key](' examples/cfgcheck/docs/codes.md)

say "What happened"
note "- A slip on the command line got a finding with the literal to write, not a page of flags."
note "- A slip in the file got FILE:LINE:COL, the finding and the advice on one line."
note "- Applying the write value at the place fixed it: done, exit 0."
note "- A limit is exit 3, \"could not tell\": never a refusal, never a pass."
note "- Every last line names its exit status, and the JSON says the same."
