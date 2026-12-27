#!/bin/sh
# Downloads what Lentera needs before you go offline (LEN-008).
#
#   scripts/offline-deps.sh
#
# Run it while you are online, from the repo root. It:
#   1. builds the runner image, so Docker keeps all its layers
#      (runner-image/build.sh pulls the base images),
#   2. checks that munit.h is in the image,
#   3. puts exercism/problem-specifications at a pinned commit into
#      $MATERIALS_DIR/problem-specifications for the practice bank.
#
# Environment:
#   MATERIALS_DIR   default materials (git ignores it)
#   HELPERS_DIR     course helper files for the image
#                   (default $MATERIALS_DIR/offline/assets/test_helpers when it exists)
#   SKIP_IMAGE=1    do not build the image
#   RUNNER_IMAGE, CA_BUNDLE, APT_PACKAGES, DOCKER_BUILD_NETWORK go to
#   runner-image/build.sh.
set -eu

# The problem-specifications commit that the importer (LEN-053) reads.
SPECS_COMMIT=81954f93026566a011560c8ae3a9a58f18c6b0fd
SPECS_REPO=https://github.com/exercism/problem-specifications.git

root=$(cd "$(dirname "$0")/.." && pwd)
materials=${MATERIALS_DIR:-$root/materials}
image=${RUNNER_IMAGE:-lentera-runner:latest}
mkdir -p "$materials"

if [ "${SKIP_IMAGE:-}" != 1 ]; then
	helpers=${HELPERS_DIR:-}
	if [ -z "$helpers" ] && [ -d "$materials/offline/assets/test_helpers" ]; then
		helpers=$materials/offline/assets/test_helpers
	fi
	echo "== runner image $image"
	"$root/runner-image/build.sh" $helpers
	docker run --rm --entrypoint test "$image" -f /usr/local/include/munit.h
	echo "munit.h: in the image"
fi

specs=$materials/problem-specifications
echo "== problem-specifications $SPECS_COMMIT"
if [ ! -d "$specs/.git" ]; then
	git init --quiet "$specs"
	git -C "$specs" remote add origin "$SPECS_REPO"
fi
if [ "$(git -C "$specs" rev-parse --quiet --verify HEAD 2>/dev/null || true)" != "$SPECS_COMMIT" ]; then
	git -C "$specs" fetch --quiet --depth 1 origin "$SPECS_COMMIT"
	git -C "$specs" -c advice.detachedHead=false checkout --quiet --force FETCH_HEAD
fi
count=$(find "$specs/exercises" -name canonical-data.json | wc -l | tr -d ' ')
echo "problem-specifications: $count problems with canonical-data.json in $specs"
echo "done: you can go offline"
