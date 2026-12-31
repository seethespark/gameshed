#!/usr/bin/env bash
# Lets GitHub deploy (.github/workflows/deploy.yml), from this machine's .env files. Run it with
# `make github-secrets`, and again after changing any of them.
#
# It makes GitHub's environments deploy-preview, for main only, and deploy-production, for vercel only, and gives each
# its secrets. GitHub gets an SSH key of its own, so it can be taken away without changing yours. Nothing
# secret is printed or put on a command line.
#
# It needs the GitHub CLI, signed in as someone who may change the repository's settings: gh auth login.
set -euo pipefail
cd "$(dirname "$0")/.."

stop() {
	echo "$1"
	exit 1
}
command -v gh >/dev/null || stop "Install the GitHub CLI first: https://cli.github.com"
gh auth status >/dev/null 2>&1 || stop "Sign in first: gh auth login"

# value prints what a .env file gives a name, as the website reads it: the first line wins, as written.
value() {
	sed -nE "s/^[[:space:]]*(export[[:space:]]+)?$2[[:space:]]*=[[:space:]]*(.*[^[:space:]])[[:space:]]*$/\\2/p" "$1" | head -n 1
}
for site in preview production; do
	[ -e ".env.$site" ] || stop "There is no .env.$site. See Set up the live and preview databases in README.md."
	for n in DATABASE_URL ENCRYPTION_KEY; do
		v=$(value ".env.$site" $n)
		[ -n "$v" ] && [ "$v" != '""' ] && [ "$v" != "''" ] || stop ".env.$site has no $n. Run: make $site"
	done
done
[ -e .env.multiplayer ] || stop "There is no .env.multiplayer. Run: make multiplayer-server"
# shellcheck disable=SC1091
. ./.env.multiplayer
[ -n "${SERVER:-}" ] && [ -n "${SSH_KEY:-}" ] || stop "Fill in SERVER and SSH_KEY in .env.multiplayer."
host=${SERVER#*@}

known=$(ssh-keygen -F "$host" | grep -v '^#' || true)
[ -n "$known" ] || stop "This machine hasn't met the server. Connect to it once with ssh, then run this again."

key=$HOME/.ssh/gameshed-github
[ -e "$key" ] || ssh-keygen -q -t ed25519 -N '' -C gameshed-github -f "$key"
# restrict: it may run commands, which is what deploying is, and nothing else, such as forwarding ports.
echo "restrict $(cat "$key.pub")" | ssh -i "$SSH_KEY" "$SERVER" \
	'read -r line && mkdir -p -m 700 ~/.ssh && touch ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && { grep -qxF "$line" ~/.ssh/authorized_keys || printf "\n%s\n" "$line" >>~/.ssh/authorized_keys; }'
ssh -i "$key" -o IdentitiesOnly=yes -o BatchMode=yes "$SERVER" true </dev/null || stop "The server didn't accept GitHub's new key."

for site in preview production; do
	env=deploy-$site branch=main
	[ $site = preview ] || branch=vercel
	printf '{"deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}' |
		gh api -X PUT "repos/{owner}/{repo}/environments/$env" --input - >/dev/null
	policies="repos/{owner}/{repo}/environments/$env/deployment-branch-policies"
	allowed=$(gh api "$policies" --jq '.branch_policies[].name')
	[ -n "$allowed" ] || gh api -X POST "$policies" -f name=$branch >/dev/null
	allowed=$(gh api "$policies" --jq '.branch_policies[].name')
	[ "$allowed" = $branch ] || stop "GitHub's $env environment must be open to $branch alone. Put that right under Settings, Environments. No secrets were sent for it."
	value ".env.$site" DATABASE_URL | gh secret set DATABASE_URL --env $env
	value ".env.$site" ENCRYPTION_KEY | gh secret set ENCRYPTION_KEY --env $env
	printf %s "$SERVER" | gh secret set SERVER --env $env
	# A pipe, not <"$key": gh installed as a snap may not read files in ~/.ssh, even ones handed to it.
	# shellcheck disable=SC2002
	cat "$key" | gh secret set SERVER_KEY --env $env
	printf %s "$known" | gh secret set SERVER_KNOWN_AS --env $env
	echo "$site: ready, for $branch only"
done
echo "To deploy now: gh workflow run deploy.yml --ref main, then the same with --ref vercel. Otherwise the next merge does."
