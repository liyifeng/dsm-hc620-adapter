#!/bin/sh
set -eu
PATH=/usr/sbin:/usr/bin:/sbin:/bin:/usr/syno/bin:/usr/syno/sbin
export PATH
[ "$(id -u)" = 0 ] || { echo 'Run as root.' >&2; exit 1; }
cd "$(dirname "$0")"
sha256sum -c SHA256SUMS
. ./target.env
. /etc.defaults/VERSION
[ "${productversion:-}" = "$DSM_VERSION" ] && [ "${buildnumber:-}" = "$DSM_BUILD" ] &&
[ "${smallfixnumber:-0}" = "$DSM_UPDATE" ] && [ "$(uname -r)" = "$KERNEL_RELEASE" ] &&
[ "$(uname -m)" = "$CPU_ARCH" ] || { echo 'DSM version or kernel mismatch.' >&2; exit 1; }
case "$(uname -a)" in *"synology_${DSM_PLATFORM}_"*) ;; *) echo 'Platform mismatch.' >&2; exit 1 ;; esac
id HC620Manager >/dev/null 2>&1 || { echo 'Install the HC620Manager SPK first.' >&2; exit 1; }
if [ -d /usr/local/etc/hc620-sa6400.installer ]; then
    echo 'Legacy installation retained. Disk changes require a separate migration.' >&2
fi
base=/usr/local/lib/hc620-manager
units=/usr/local/lib/systemd/system
state=/usr/local/etc/hc620-manager
[ ! -e "$base" ] && [ ! -e "$units/hc620-manager.service" ] && [ ! -e "$units/hc620-manager-guard.service" ] || {
    echo 'Root service already exists; use upgrade.sh.' >&2; exit 1;
}
install -d -m 0755 "$base" "$units"
cp -R bin runtime modules units "$base/"
install -m 0755 uninstall.sh upgrade.sh "$base/"
chown -R root:root "$base"
chmod -R go-w "$base"
# The gateway executes this root-owned binary as the package account.
# Installation uses umask 077, so restore traversal and execution explicitly.
chmod 0755 "$base/bin" "$base/bin/hc620-manager"
install -d -m 0700 "$state" "$state/volumes"
for unit in hc620-manager-guard.service hc620-manager.service; do
    install -m 0644 "$base/units/$unit" "$units/$unit"
done
systemctl daemon-reload
systemctl enable hc620-manager-guard.service hc620-manager.service
if [ "${1:-}" = --defer-start ]; then
    echo 'Root service installed; start deferred.'
    exit 0
fi
systemctl start hc620-manager-guard.service
systemctl start hc620-manager.service
echo 'Root service installed. Start HC620 Manager in Package Center.'
