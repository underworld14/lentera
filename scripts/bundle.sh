#!/bin/sh
# bundle.sh: build one archive to copy to a Linux VM (LEN-069).
#
# Usage: scripts/bundle.sh
#
# The archive has:
#   lentera                 the binary, with the frontend inside
#   cli/                    the lentera CLI for students (linux and macOS)
#   deploy/                 the systemd units, Caddyfile and env example
#   runner-image/           the files to build the sandbox image on the VM
#   materials/lms-data/     the course content
#   materials/offline/      the images, test helpers and project solutions
#   materials/video-map.json  the Drive file ids of the videos
#
# The videos are not in the archive. On the VM the reader plays them from
# Drive through video-map.json. The capture tools, the venv and the owner's
# notes are not in the archive.
#
# Environment:
#   MATERIALS   the materials folder (default: materials)
#   GOARCH      the CPU of the VM (default: amd64)
#   OUT         the output folder (default: dist)
set -eu

arch=${GOARCH:-amd64}
out=${OUT:-dist}
stage=$out/lentera-bundle

rm -rf "$stage"
mkdir -p "$stage"
scripts/content.sh copy "$stage"
scripts/build.sh "$stage"
cp -R deploy runner-image "$stage/"

# COPYFILE_DISABLE stops the ._ files that macOS tar adds.
COPYFILE_DISABLE=1 tar -czf "$out/lentera-bundle.tar.gz" -C "$out" lentera-bundle
echo "bundle: $out/lentera-bundle.tar.gz ($(du -h "$out/lentera-bundle.tar.gz" | cut -f1), linux/$arch)"
