#!/bin/sh
# Builds the sandbox image.
#
#   runner-image/build.sh [HELPERS_DIR]
#
# HELPERS_DIR holds the course helper files (unit_test.js, unit_test.ts and
# others). They come from materials/, so they are not in git. Without
# HELPERS_DIR, the image has no course helpers.
#
# Environment:
#   RUNNER_IMAGE   image tag (default lentera-runner:latest)
#   CA_BUNDLE      CA file for a TLS proxy (optional, not kept in the image)
#   APT_PACKAGES   Debian packages to add (default sqlite3)
set -eu

here=$(cd "$(dirname "$0")" && pwd)
image=${RUNNER_IMAGE:-lentera-runner:latest}
helpers=${1:-}

context=$(mktemp -d)
trap 'rm -rf "$context"' EXIT
cp "$here/Dockerfile" "$here/sandbox-init" "$here/lentera-run" "$here/lentera-python" "$context/"
mkdir -p "$context/python/pyodide"
cp "$here"/python/pyodide/*.py "$context/python/pyodide/"
mkdir "$context/proxy"
cp "$here/proxy/main.go" "$here/proxy/learnhttp.go" "$context/proxy/"
mkdir "$context/gomod"
cp "$here"/gomod/go.mod "$here"/gomod/go.sum "$here"/gomod/warm.go "$context/gomod/"
mkdir "$context/helpers"
if [ -n "$helpers" ]; then
	find "$helpers" -maxdepth 1 -type f \( -name '*.js' -o -name '*.ts' -o -name '*.h' -o -name '*.c' -o -name '*.py' -o -name '*.json' \) \
		-exec cp {} "$context/helpers/" \;
	echo "helpers: $(ls "$context/helpers" | tr '\n' ' ')"
fi

set -- --tag "$image"
if [ -n "${CA_BUNDLE:-}" ]; then
	set -- "$@" --secret "id=ca,src=$CA_BUNDLE"
fi
if [ -n "${APT_PACKAGES+set}" ]; then
	set -- "$@" --build-arg "APT_PACKAGES=$APT_PACKAGES"
fi
if [ -n "${DOCKER_BUILD_NETWORK:-}" ]; then
	set -- "$@" --network "$DOCKER_BUILD_NETWORK"
fi
docker build "$@" "$context"
echo "built $image"
