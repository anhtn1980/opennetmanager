#!/bin/sh
# Checks the images built by "make image-multiarch" (SPEC-004 SEC-073, SEC-081).
# Run through "make image-verify", which sets the variables below.
set -eu

: "${DOCKER:?}" "${GO:?}" "${IMAGE:?}" "${IMAGE_OUT:?}" "${IMAGE_ARCHS:?}"
: "${EXPECT_VERSION:?}" "${EXPECT_COMMIT:?}"

cid=""
cleanup() {
	if [ -n "$cid" ]; then "$DOCKER" rm -f "$cid" >/dev/null; cid=""; fi
}
trap cleanup EXIT

fail() {
	echo "image-verify: $*" >&2
	exit 1
}

# expect <what> <wanted> <got>
expect() {
	[ "$2" = "$3" ] || fail "$1: want '$2', got '$3'"
	echo "ok: $1 = $3"
}

# contains <what> <fixed string> <text>
contains() {
	case "$3" in
	*"$2"*) echo "ok: $1 contains '$2'" ;;
	*) fail "$1 lacks '$2': $3" ;;
	esac
}

module=$("$GO" list -m)

echo "== smoke linux/amd64 (read-only root, no capabilities, no network)"
out=$("$DOCKER" run --rm --network none --read-only --cap-drop ALL \
	--security-opt no-new-privileges "$IMAGE:ci-amd64" version)
echo "$out"
contains "version output" "version=$EXPECT_VERSION " "$out"
contains "version output" "commit=$EXPECT_COMMIT " "$out"
contains "version output" "platform=linux/amd64" "$out"

for arch in $IMAGE_ARCHS; do
	ref="$IMAGE:ci-$arch"
	echo "== inspect linux/$arch"
	expect "architecture" "$arch" "$("$DOCKER" image inspect --format '{{.Architecture}}' "$ref")"
	expect "user" "65532:65532" "$("$DOCKER" image inspect --format '{{.Config.User}}' "$ref")"
	expect "entrypoint" '["/onm-server"]' "$("$DOCKER" image inspect --format '{{json .Config.Entrypoint}}' "$ref")"
	env_names=$("$DOCKER" image inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$ref" |
		sed -e 's/=.*//' -e '/^$/d' | sort | tr '\n' ' ')
	expect "environment variable names" "PATH SSL_CERT_FILE " "$env_names"

	cid=$("$DOCKER" create --platform "linux/$arch" "$ref" version)
	"$DOCKER" export "$cid" | tar -tv --numeric-owner >"$IMAGE_OUT/files-$arch.txt"
	"$DOCKER" cp "$cid:/onm-server" "$IMAGE_OUT/onm-server-$arch"
	cleanup

	if grep -E '(^|[ /])(sh|bash|dash|ash|zsh|busybox)( -> .*)?$' "$IMAGE_OUT/files-$arch.txt"; then
		fail "the image contains a shell"
	fi
	echo "ok: no shell among $(wc -l <"$IMAGE_OUT/files-$arch.txt") files"
	grep -E '^drwx------ +65532/65532 .* var/lib/onm/$' "$IMAGE_OUT/files-$arch.txt" ||
		fail "var/lib/onm is not a 0700 directory of 65532:65532"

	info=$("$GO" version -m "$IMAGE_OUT/onm-server-$arch")
	for want in "GOARCH=$arch" "GOOS=linux" "CGO_ENABLED=0" "-trimpath=true"; do
		contains "build info of the binary" "$want" "$info"
	done
	# Go links the embedded files only into a binary that imports package web.
	deps=$("$GO" list -deps ./cmd/onm-server)
	if printf '%s\n' "$deps" | grep -q -x "$module/web"; then
		# Vite rewrites the script tag; the source index.html points at /src/.
		grep -a -q 'type="module" crossorigin src="/assets/' "$IMAGE_OUT/onm-server-$arch" ||
			fail "the binary does not embed a built UI"
		echo "ok: the binary embeds the built UI"
	else
		echo "NOT CHECKED: cmd/onm-server does not import $module/web yet, so no binary holds the UI"
	fi

	echo "== docker history linux/$arch"
	"$DOCKER" history --no-trunc --format '{{.CreatedBy}}' "$ref" | tee "$IMAGE_OUT/history-$arch.txt"
	if grep -i -E '(passw(or)?d|secret|token|api_?key|private_?key|credential)[a-z_]*=' "$IMAGE_OUT/history-$arch.txt"; then
		fail "the image history assigns a secret-like variable"
	fi
	echo "ok: no secret-like assignment in the history"
	echo "linux/$arch image size: $("$DOCKER" image inspect --format '{{.Size}}' "$ref") bytes," \
		"binary: $(wc -c <"$IMAGE_OUT/onm-server-$arch") bytes"
done
