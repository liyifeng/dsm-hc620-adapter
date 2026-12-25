#!/bin/sh
set -eu

if [ "$#" -lt 3 ] || [ "$#" -gt 4 ]; then
    printf '%s\n' 'Usage: build-modules.sh TARGET KERNEL_SOURCE CROSS_COMPILE [OUTPUT]' >&2
    exit 2
fi
project=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
target=$(CDPATH= cd -- "$1" && pwd)
kernel=$(CDPATH= cd -- "$2" && pwd)
cross=$3
. "$target/target.env"

if [ "$#" -eq 4 ]; then
    output=$4
else
    output="$project/build/$DSM_SERIES/$CPU_ARCH/$KERNEL_RELEASE/$DSM_PLATFORM"
fi
default_config="$kernel/synology/synoconfigs/$DSM_PLATFORM"
if [ -f "$target/kernel/config/$DSM_PLATFORM" ]; then
    default_config="$target/kernel/config/$DSM_PLATFORM"
fi
config=${HC620_KERNEL_CONFIG:-$default_config}
[ -f "$config" ] || {
    printf '%s\n' "Missing matching kernel config: $config" >&2
    exit 1
}
[ -f "$target/kernel/modules/Makefile" ] || {
    printf '%s\n' "Missing module source snapshot: $target/kernel/modules" >&2
    exit 1
}

mkdir -p "$output"
output=$(CDPATH= cd -- "$output" && pwd)
cp -R "$target/kernel/modules/." "$output/"
cp "$config" "$kernel/.config"
"$kernel/scripts/config" --file "$kernel/.config" -d MODULE_SIG_ALL -d DEBUG_INFO_BTF -d DEBUG_INFO_COMPRESSED
if [ "${KBUILD_DEBUG_INFO:-default}" = disabled ]; then
    "$kernel/scripts/config" --file "$kernel/.config" -d DEBUG_INFO
fi
if [ -n "${HC620_MODULE_SYMVERS:-}" ]; then
    cp "$HC620_MODULE_SYMVERS" "$kernel/Module.symvers"
fi

kmake() {
    make -C "$kernel" ARCH="$KBUILD_ARCH" CROSS_COMPILE="$cross" HOSTCC="${HOSTCC:-cc}" \
        LOCALVERSION=+ WERROR=0 CONFIG_MODULE_SIG_FORMAT= CONFIG_SYSTEM_TRUSTED_KEYRING= \
        CONFIG_SYSTEM_REVOCATION_LIST= "$@"
}

kmake olddefconfig modules_prepare
actual=$(kmake -s kernelrelease)
[ "$actual" = "$KERNEL_RELEASE" ] || {
    printf '%s\n' "Build produced $actual; expected $KERNEL_RELEASE" >&2
    exit 1
}
# A complete target Module.symvers remains preferable. The VM load test
# checks the imported symbols when the vendor source package lacks it.
kmake M="$output" KBUILD_MODPOST_WARN=1 modules
test -s "$output/hc620-sd.ko"
test -s "$output/dm-hc620-zoned.ko"

cp "$target/target.env" "$output/target.env"
(
    cd "$output"
    sha256sum hc620-sd.ko dm-hc620-zoned.ko > SHA256SUMS
)
