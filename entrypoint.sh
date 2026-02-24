#!/bin/sh
set -e

# Fix ownership of the state directory for bind-mounted volumes.
# Required for rootless Podman where UID remapping means the container
# user cannot write to host-owned directories.
if [ "$(id -u)" = "0" ]; then
    chown -R kustainer:kustainer /data/state
    exec su-exec kustainer "$0" "$@"
fi

exec ./kustainer-ui "$@"
