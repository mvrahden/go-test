#!/bin/sh
# Hands an agent hook event on stdin to `gotest hook <event>`, which holds
# the logic. The CLI is the module's `go tool gotest` when go.mod declares
# the tool, else `gotest` on PATH. Without one that knows the hook command,
# it prints nothing. It always exits 0 and never downloads.

event=$1
input=$(cat)

# Most events are none of gotest's business; skip starting a CLI for them.
case $event in
post-edit) case $input in *_test.go*) ;; *) exit 0 ;; esac ;;
pre-shell) case $input in *go*test*) ;; *) exit 0 ;; esac ;;
stop)
	# The end of a turn is audited only in a checkout with a changed or
	# untracked Go file.
	changed=$(git status --porcelain --untracked-files=all 2>/dev/null) || exit 0
	printf '%s\n' "$changed" | grep -Eq '\.go"?$' || exit 0
	;;
esac

# answer runs the hook with the CLI given as arguments, once it knows the
# hook command; an older gotest would read "hook" as a package.
answer() {
	case $("$@" help hook 2>/dev/null) in
	"gotest hook"*) ;;
	*) return 1 ;;
	esac
	out=$(printf '%s' "$input" | "$@" hook "$event" 2>/dev/null) || return 1
	emit "$out"
	exit 0
}

# note is the note on a bare gotest, set below; JSON-safe as written.
note=
context='"additionalContext":"'

# emit prints the CLI's answer $1 with the note joined to its context, or
# the note alone in the shape the CLI answers in.
emit() {
	if [ -z "$note" ]; then
		[ -n "$1" ] && printf '%s\n' "$1"
	elif [ -n "$1" ]; then
		case $1 in
		*"$context"*) printf '%s%s%s\\n\\n%s\n' "${1%%"$context"*}" "$context" "$note" "${1#*"$context"}" ;;
		*) printf '%s\n' "$1" ;;
		esac
	else
		printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse",%s%s"}}\n' "$context" "$note"
	fi
}

# module_root prints the directory of the go.mod at or above $1.
module_root() {
	dir=$1
	while [ -n "$dir" ]; do
		if [ -f "$dir/go.mod" ]; then
			printf '%s' "$dir"
			return 0
		fi
		[ "$dir" = / ] && return 1
		dir=$(dirname "$dir")
	done
	return 1
}

# tool_line matches the go.mod line that declares the gotest tool.
tool_line='^[[:space:]]*(tool[[:space:]]+)?github\.com/mvrahden/go-test/cmd/gotest[[:space:]]*$'

# A bare gotest word starting a simple command runs the gotest on PATH;
# in a module that pins the tool, say so. The input is the event's JSON.
bare_gotest='("command"[[:space:]]*:[[:space:]]*"|&&|\|\||[;|(]|\\n)[[:space:]]*(([A-Za-z_][A-Za-z0-9_]*=[^[:space:]"]*|env|exec|time)[[:space:]]+)*gotest([[:space:]]|"|;|&|\||\)|$)'
if [ "$event" = pre-shell ] && printf '%s' "$input" | grep -Eq "$bare_gotest"; then
	for start in "$PWD" "${CLAUDE_PROJECT_DIR:-}"; do
		[ -n "$start" ] || continue
		root=$(module_root "$start") || continue
		if grep -Eq "$tool_line" "$root/go.mod"; then
			note='This runs the gotest first on PATH, whatever version it is, not the one this module pins in go.mod with its tool line: run `go tool gotest` with the same arguments instead.'
		fi
		break
	done
fi

export GOPROXY=off
if command -v go >/dev/null 2>&1; then
	for start in "$PWD" "${CLAUDE_PROJECT_DIR:-}"; do
		[ -n "$start" ] || continue
		root=$(module_root "$start") || continue
		if grep -Eq "$tool_line" "$root/go.mod"; then
			(cd "$root" && answer go tool gotest)
			[ $? -eq 0 ] && exit 0
		fi
	done
fi
if command -v gotest >/dev/null 2>&1; then
	answer gotest
fi
emit ""
exit 0
