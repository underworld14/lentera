#!/bin/sh
# content.sh: collect the private course content for the VM.
#
#   scripts/content.sh copy DIR   copy the content to DIR/materials
#   scripts/content.sh push       upload the content to Google Drive. The VM
#                                 installs it in 10 minutes or less
#
# Environment:
#   MATERIALS        the materials folder (default: materials)
#   CONTENT_REMOTE   the rclone folder (default: :drive:lentera-content)
set -eu

materials=${MATERIALS:-materials}
remote=${CONTENT_REMOTE:-:drive:lentera-content}

copy() {
	for f in "$materials/lms-data/catalog.json" "$materials/video-map.json" "$materials/offline/assets/test_helpers"; do
		if [ ! -e "$f" ]; then
			echo "content: $f is missing" >&2
			exit 1
		fi
	done
	home=$(cd "$materials" && pwd -P)
	if grep -rlqF -e "$home" -e "$(dirname "$home")" "$materials/lms-data"; then
		echo "content: lms-data has paths of this computer. Run materials/capture/export_lms.py again." >&2
		exit 1
	fi

	mkdir -p "$1/materials/offline/courses"
	cp -R "$materials/lms-data" "$1/materials/"
	cp "$materials/video-map.json" "$1/materials/"
	cp -R "$materials/offline/assets" "$1/materials/offline/"
	for dir in "$materials"/offline/courses/*/solutions; do
		course=$(basename "$(dirname "$dir")")
		mkdir -p "$1/materials/offline/courses/$course"
		cp -R "$dir" "$1/materials/offline/courses/$course/"
	done
	if [ -f "$materials/practice-concepts.json" ]; then
		cp "$materials/practice-concepts.json" "$1/materials/"
	fi
}

push() {
	stage=$(mktemp -d)
	trap 'rm -rf "$stage"' EXIT
	copy "$stage"
	CONTENT_DIR="$stage/materials/lms-data" go run . content:check
	# COPYFILE_DISABLE stops the ._ files that macOS tar adds.
	COPYFILE_DISABLE=1 tar -czf "$stage/content.tar.gz" -C "$stage" materials
	(cd "$stage" && shasum -a 256 content.tar.gz > content.sha256)
	# Google blocks new sign-ins to the shared rclone app, so rclone uses the
	# gcloud login. Make it one time: gcloud auth login --enable-gdrive-access
	RCLONE_DRIVE_TOKEN=$(printf '{"access_token":"%s","token_type":"Bearer"}' "$(gcloud auth print-access-token)")
	export RCLONE_DRIVE_TOKEN
	# The VM reads content.sha256 first, so it goes last.
	rclone copyto "$stage/content.tar.gz" "$remote/content.tar.gz"
	rclone copyto "$stage/content.sha256" "$remote/content.sha256"
	echo "content: uploaded $(du -h "$stage/content.tar.gz" | cut -f1) to $remote"
}

case ${1:-} in
copy) copy "$2" ;;
push) push ;;
*)
	echo "usage: scripts/content.sh copy DIR | push" >&2
	exit 2
	;;
esac
