#!/bin/bash
# Asks the live site to delete the records whose time is up (specs/deletion.md). gameshed-daily.timer
# runs it each night. The site does the work, so this server holds no database password: only a secret
# that can start a run and nothing else.
#
#   daily.sh https://gameshed.fun FILE     FILE holds the header with the secret
set -uo pipefail
site=$1 header=$2 wait=${WAIT:-60}

for ((n = 1; n <= 30; n++)); do
	said=$(curl -fsS --max-time 120 -X POST -H "@$header" "$site/cron/tidy")
	case $said in
	*'"finished":true'*)
		echo "done: $said" # counts only
		exit 0
		;;
	*'"finished":false'*) ;; # out of time, with more to do
	*) sleep "$wait" ;;
	esac
done
echo "the site hasn't finished a run"
exit 1
