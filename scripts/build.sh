#!/bin/sh
# build.sh DIR: build the Lentera binary and the student CLI into DIR.
# The bundle and the GitHub release use it. It needs no course content.
#
# Environment:
#   GOARCH   the CPU of the VM (default: amd64)
set -eu

mkdir -p "$1/cli"
out=$(cd "$1" && pwd -P)
arch=${GOARCH:-amd64}

npm run build
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$out/lentera" .

# The lentera CLI for students (LEN-094). The app serves these from /cli/.
version=$(git describe --always --dirty 2>/dev/null || echo dev)
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
	(cd cli && CGO_ENABLED=0 GOOS=${target%/*} GOARCH=${target#*/} go build -trimpath \
		-ldflags "-s -w -X lentera/cli.Version=$version" \
		-o "$out/cli/lentera-${target%/*}-${target#*/}" ./cmd/lentera)
done
