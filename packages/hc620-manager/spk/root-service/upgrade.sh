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
base=/usr/local/lib/hc620-manager
units=/usr/local/lib/systemd/system
[ -x "$base/bin/hc620-manager" ] && [ ! -e "$base.new" ] && [ ! -e "$base.previous" ] || {
    echo 'Existing service missing or previous upgrade needs review.' >&2; exit 1;
}
install -d -m 0755 "$base.new"
cp -R bin runtime modules units "$base.new/"
install -m 0755 uninstall.sh upgrade.sh "$base.new/"
chown -R root:root "$base.new"
chmod -R go-w "$base.new"
chmod 0755 "$base.new/bin" "$base.new/bin/hc620-manager"
active=no
if systemctl is-active --quiet hc620-manager.service; then
    active=yes
    # A failed ExecStop cannot prevent systemd from terminating the service.
    if ! "$base/bin/hc620-manager" quiesce; then
        rm -rf "$base.new"
        echo 'Cannot safely stop active volumes; upgrade cancelled.' >&2
        exit 1
    fi
    systemctl stop hc620-manager.service
fi
if ! "$base/bin/hc620-manager" release-modules; then
    rm -rf "$base.new"
    if [ "$active" = yes ]; then
        systemctl start hc620-manager.service || :
    fi
    echo 'Module release failed; upgrade cancelled.' >&2
    exit 1
fi
mv "$base" "$base.previous"
mv "$base.new" "$base"
for unit in hc620-manager-guard.service hc620-manager.service; do
    install -m 0644 "$base/units/$unit" "$units/$unit"
done
systemctl daemon-reload
systemctl enable hc620-manager-guard.service hc620-manager.service
if [ "$active" = yes ] && ! systemctl start hc620-manager.service; then
    systemctl stop hc620-manager.service || :
    mv "$base" "$base.failed"
    mv "$base.previous" "$base"
    for unit in hc620-manager-guard.service hc620-manager.service; do
        install -m 0644 "$base/units/$unit" "$units/$unit"
    done
    systemctl daemon-reload
    systemctl start hc620-manager.service || :
    echo 'Upgrade failed; previous files restored. New files retained for review.' >&2
    exit 1
fi
rm -rf "$base.previous"
echo 'Root service upgraded; volume configuration retained.'
