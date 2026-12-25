#!/usr/bin/env python3
"""Verify a root service bundle without extracting or executing it."""
import argparse
import hashlib
from pathlib import Path, PurePosixPath
import tarfile


def verify(path):
    files = {}
    with tarfile.open(path, "r:gz") as archive:
        for member in archive:
            name = PurePosixPath(member.name)
            if name.is_absolute() or ".." in name.parts or member.issym() or member.islnk():
                raise ValueError(f"Unsafe archive member {name}")
            if member.isfile():
                if str(name) in files:
                    raise ValueError(f"Duplicate member {name}")
                files[str(name)] = archive.extractfile(member).read()
                if str(name) == "bin/hc620-manager" and not member.mode & 0o111:
                    raise ValueError("Root service binary is not executable")
    expected = {"install.sh", "upgrade.sh", "uninstall.sh", "target.env", "bin/hc620-manager",
                "runtime/hc620-sa6400", "runtime/hc620-sa6400-direct", "units/hc620-manager.service",
                "units/hc620-manager-guard.service", "modules/hc620-sd.ko", "modules/dm-hc620-zoned.ko"}
    if not expected <= files.keys():
        raise ValueError(f"Missing files: {expected - files.keys()}")
    sums = {}
    for line in files["SHA256SUMS"].decode().splitlines():
        digest, name = line.split("  ", 1)
        sums[name] = digest
    if set(sums) != files.keys() - {"SHA256SUMS"}:
        raise ValueError("Checksum manifest does not cover all files")
    for name, digest in sums.items():
        if hashlib.sha256(files[name]).hexdigest() != digest:
            raise ValueError(f"Checksum mismatch: {name}")
    if b"/usr/local/lib/hc620-manager/" not in files["units/hc620-manager.service"]:
        raise ValueError("Invalid service executable path")
    print(f"OK {path.name}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("bundles", nargs="+", type=Path)
    for bundle in parser.parse_args().bundles:
        verify(bundle)
