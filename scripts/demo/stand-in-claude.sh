#!/bin/sh
# stand-in-claude.sh: plays a coding CLI in the README's office recording.
# It speaks the stream format of `claude -p`, edits nothing and calls no
# model, so a recording costs nothing and is the same every time. The
# README says the agents in it are stand-ins.
case "$*" in *--version*) echo "2.1.355 (Claude Code)"; exit 0 ;; esac
url="" prev=""
for a in "$@"; do
	if [ "$prev" = --mcp-config ] && [ -f "$a" ]; then
		url=$(sed -n 's/.*"url":"\([^"]*\)".*/\1/p' "$a")
	fi
	prev=$a
done
call() {
	[ -z "$url" ] || curl -s -o /dev/null -H 'Content-Type: application/json' -d "$1" "$url"
}
call '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' # DHI checks that its tools were loaded
said="$* $(cat)"
echo '{"type":"system","subtype":"init"}'
# Everyone reads the whole channel, so the newest ask is this agent's own.
case "$said" in
*"write tests for it"*) part=tests files="middleware/ratelimit_test.go middleware/ratelimit.go middleware/ratelimit_test.go" ;;
*"write the docs page"*) part=docs files="docs/limits.md docs/index.md docs/limits.md" ;;
*) part=code files="handlers/users.go middleware/ratelimit.go main.go" ;;
esac
i=0
for f in $files $files; do
	i=$((i + 1))
	echo '{"type":"assistant","message":{"id":"m'$i'","usage":{"input_tokens":900,"output_tokens":80},"content":[{"type":"tool_use","name":"Edit","id":"t'$i'","input":{"file_path":"'"$f"'"}}]}}'
	if [ "$i$part" = 2docs ]; then # one question for you, answered in the recording
		call '{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"permission_request","arguments":{"kind":"network","target":"example.com, for the published limits","reason":"the docs page should link to them"}}}'
	fi
	sleep 8
done
echo '{"type":"result","subtype":"success","is_error":false,"result":"Done.","total_cost_usd":0.12,"usage":{"input_tokens":4500,"output_tokens":400}}'
