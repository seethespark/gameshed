#!/bin/bash
# Tests daily.sh against a pretend site.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d)
trap 'rm -rf "${T:?}"' EXIT
mkdir "$T/bin"
cat >"$T/bin/curl" <<EOF
#!/bin/bash
echo "\$*" >>"$T/asked"
n=\$(wc -l <"$T/asked")
line=\$(sed -n "\${n}p" "$T/answers")
[ "\$line" = refused ] && exit 22
echo "\${line:-$(printf '')}"
EOF
chmod +x "$T/bin/curl"
export PATH="$T/bin:$PATH" WAIT=0
check() { # name, answers, whether it should work, how often it asks
	printf '%b' "$2" >"$T/answers"
	: >"$T/asked"
	if "$here/daily.sh" https://site.example "$T/header" >"$T/said" 2>&1; then got=yes; else got=no; fi
	[ "$got $(wc -l <"$T/asked" | tr -d ' ')" = "$3 $4" ] || {
		echo "FAIL $1: $got after $(wc -l <"$T/asked")"
		exit 1
	}
	echo "ok   $1"
}
more='{"counts":{},"finished":false}\n' finished='{"counts":{},"finished":true}\n'
check "one run is enough" "$finished" yes 1
check "asks again while there is more to do" "$more$more$finished" yes 3
check "tries again after a refusal" "refused\n$finished" yes 2
check "gives up in the end, and says so" "refused\n" no 30
if grep -q Bearer "$T/asked"; then
	echo "FAIL the secret is on the command line"
	exit 1
fi
