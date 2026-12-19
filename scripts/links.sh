#!/bin/sh
# Adapted from throwline's scripts/links.sh (Apache-2.0); see NOTICE.
#
# Check every link in the repository's Markdown files and llms.txt that points into this
# repository: relative links, links to github.com/ravistakumar/yardarm/blob/main/... and
# raw.githubusercontent.com/ravistakumar/yardarm/main/..., and #anchors into Markdown files.
# Other web links are not fetched. Prints one line per broken link and exits 1 when there is any.
#
#   sh scripts/links.sh            every tracked or new, not ignored, *.md file, and llms.txt,
#                                  except the working notes under .superpowers/
#   sh scripts/links.sh FILE...    only these files
#
# Outside a git checkout it finds the files itself, leaving out .git, .superpowers, .claude, bin
# and dist.
#
# Anchors follow GitHub's rule: the heading text, lower-cased, with everything but letters, digits,
# spaces, hyphens and underscores removed, and spaces turned into hyphens; a repeated heading gets
# -1, -2 and so on. Headings are ATX headings (#) outside fenced code.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$root"

repo=ravistakumar/yardarm

# links FILE: "LINE<TAB>TARGET" for each inline link or image, [text](target), outside code.
links() {
	awk '
	/^[ \t]*(```|~~~)/ { fence = !fence; next }
	fence { next }
	{
		line = $0
		gsub(/`[^`]*`/, "", line)
		while (match(line, /\]\([^) \t]+( "[^"]*")?\)/)) {
			t = substr(line, RSTART + 2, RLENGTH - 3)
			sub(/ ".*$/, "", t)
			print NR "\t" t
			line = substr(line, RSTART + RLENGTH)
		}
	}' "$1"
}

# anchors FILE: the anchor of each heading in FILE, one per line.
anchors() {
	awk '
	/^[ \t]*(```|~~~)/ { fence = !fence; next }
	fence { next }
	/^#+ / {
		h = $0
		sub(/^#+ +/, "", h)
		sub(/ +#+ *$/, "", h)
		while (match(h, /\[[^]]*\]\([^)]*\)/)) {
			m = substr(h, RSTART + 1, RLENGTH - 1)
			sub(/\]\(.*$/, "", m)
			h = substr(h, 1, RSTART - 1) m substr(h, RSTART + RLENGTH)
		}
		h = tolower(h)
		gsub(/[^a-z0-9 _-]/, "", h)
		gsub(/ /, "-", h)
		if (h in count) { print h "-" count[h] } else { print h }
		count[h]++
	}' "$1"
}

if [ $# -gt 0 ]; then
	files=$*
elif git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
	files=$(git ls-files -co --exclude-standard -- '*.md' 'llms.txt' | grep -v '^\.superpowers/' | LC_ALL=C sort)
else
	files=$(find . \( -name .git -o -name .superpowers -o -name .claude -o -path ./bin -o -path ./dist \) -prune \
		-o -type f \( -name '*.md' -o -name llms.txt \) -print | sed 's|^\./||' | LC_ALL=C sort)
fi
if [ -z "$files" ]; then
	echo "FAILED: links: no Markdown file found, so nothing was checked"
	exit 1
fi

broken=0
checked=0
tab=$(printf '\t')
list=$(mktemp "${TMPDIR:-/tmp}/links.XXXXXX")
trap 'rm -f "$list"' EXIT
trap 'exit 2' INT TERM
for f in $files; do
	[ -f "$f" ] || { echo "links: $f: no such file" >&2; broken=$((broken + 1)); continue; }
	dir=$(dirname "$f")
	links "$f" >"$list" || exit 2
	while IFS=$tab read -r n target; do
		base=$dir
		case $target in
		https://github.com/$repo/blob/main/* | https://github.com/$repo/tree/main/*)
			p=${target#https://github.com/"$repo"/*/main/}
			base=.
			;;
		https://raw.githubusercontent.com/$repo/main/*)
			p=${target#https://raw.githubusercontent.com/"$repo"/main/}
			base=.
			;;
		*://* | mailto:*) continue ;;
		*) p=$target ;;
		esac
		checked=$((checked + 1))
		path=${p%%#*}
		anchor=
		case $p in *'#'*) anchor=${p#*#} ;; esac
		if [ -z "$path" ]; then
			dest=$f
		else
			dest="$base/$path"
		fi
		if [ ! -e "$dest" ]; then
			echo "$f:$n: link to $target: $dest does not exist"
			broken=$((broken + 1))
			continue
		fi
		if [ -n "$anchor" ]; then
			case $dest in
			*.md)
				if ! anchors "$dest" | grep -Fxq -- "$anchor"; then
					echo "$f:$n: link to $target: $dest has no heading for #$anchor"
					broken=$((broken + 1))
				fi
				;;
			esac
		fi
	done <"$list"
done

if [ "$broken" -gt 0 ]; then
	echo "FAILED: links: $broken broken of $checked checked"
	exit 1
fi
echo "links: $checked checked, 0 broken"
