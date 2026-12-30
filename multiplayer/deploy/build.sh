#!/bin/sh
# Builds the service and the load test for Linux VMs, into multiplayer/dist/.
set -eu
cd "$(dirname "$0")/.."
for arch in amd64 arm64; do
	for command in multiplayer loadtest; do
		CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags='-s -w' -o "dist/$command-linux-$arch" "./cmd/$command"
	done
done
ls -l dist
