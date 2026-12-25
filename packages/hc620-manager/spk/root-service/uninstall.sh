#!/bin/sh
set -eu
PATH=/usr/sbin:/usr/bin:/sbin:/bin:/usr/syno/bin:/usr/syno/sbin
export PATH
[ "$(id -u)" = 0 ] || { echo 'Run as root.' >&2; exit 1; }
# The helper also works with stopped units and no daemon socket.
exec /usr/local/lib/hc620-manager/bin/hc620-manager remove-service --local-confirm
