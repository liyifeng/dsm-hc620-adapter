#!/usr/bin/env python3
"""Inspect a locally built SPK without installing it."""
import argparse
import hashlib
import io
import json
from pathlib import Path, PurePosixPath
import re
import subprocess
import tarfile


def unpack(data):
    result = {}
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:*") as archive:
        for member in archive:
            path = PurePosixPath(member.name)
            if path.is_absolute() or ".." in path.parts or member.issym() or member.islnk():
                raise ValueError(f"Unsafe archive member: {member.name}")
            if member.isfile():
                if member.name in result:
                    raise ValueError(f"Duplicate member: {member.name}")
                result[member.name] = (archive.extractfile(member).read(), member.mode)
    return result


def verify_ui(inner):
    # DSM may load package UI assets into its own desktop document.
    assets = {n for n in inner if n.startswith("ui/") and n.endswith((".css", ".js"))}
    if assets != {"ui/hc620-manager.css", "ui/hc620-manager.js"}:
        raise ValueError(f"Unexpected DSM UI resources: {sorted(assets)}")
    html = inner["ui/index.html"][0].decode()
    for tag in ('<html id="hc620-manager"', 'href="hc620-manager.css"', 'src="hc620-manager.js"'):
        if tag not in re.sub(r'\?v=[0-9]+(?=")', '', html):
            raise ValueError(f"Missing isolated application entry: {tag}")
    # This stylesheet uses flat rules, comma lists and media blocks only.
    css = inner["ui/hc620-manager.css"][0].decode()
    if "@import" in css or css.count("{") != css.count("}"):
        raise ValueError("Unsafe stylesheet structure")
    for group in re.findall(r"([^{}]+)\{", css):
        if re.fullmatch(r"@media\s*\([^{}]+\)", group.strip()):
            continue
        for selector in group.split(","):
            if not re.match(r"^html#hc620-manager(?: |$)", selector.strip()):
                raise ValueError(f"Unscoped DSM selector: {selector}")


def parse_build(version):
    match = re.fullmatch(r"([0-9]+\.[0-9]+\.[0-9]+)-([0-9]{4})", version)
    if not match or match[2] == "0000":
        raise ValueError(f"Invalid package version: {version}")
    # Archived SPKs encoded the build in the patch component, through r42.
    legacy = re.fullmatch(r"1\.0\.([0-9]+)-0001", version)
    if legacy and 9 <= int(legacy[1]) <= 42:
        return int(legacy[1])
    return int(match[2])


def verify(path):
    outer = unpack(path.read_bytes())
    privilege = json.loads(outer["conf/privilege"][0])
    if privilege != {"defaults": {"run-as": "package"}}:
        raise ValueError("Package must use unprivileged lifecycle scripts")
    info = dict(re.findall(r'^([a-z_]+)="([^"\n]*)"$', outer["INFO"][0].decode(), re.M))
    for field in ("package", "version", "arch", "os_min_ver", "maintainer", "dsmuidir"):
        if not info.get(field):
            raise ValueError(f"Missing INFO field: {field}")
    package = outer["package.tgz"][0]
    if hashlib.md5(package).hexdigest() != info["checksum"]:
        raise ValueError("Invalid package.tgz checksum")
    inner = unpack(package)
    build = parse_build(info["version"])
    html = inner["ui/index.html"][0].decode()
    cache_versions = re.findall(r'(?:hc620-manager\.css|hc620-manager\.js)\?v=([0-9]+)', html)
    if cache_versions != [str(build), str(build)]:
        raise ValueError("UI asset cache versions must match the package build")
    resource = json.loads(outer["conf/resource"][0])
    if resource or info.get("adminport"):
        raise ValueError("Native DSM UI must not register a separate port")
    if "ui/api.cgi" not in inner or not inner["ui/api.cgi"][1] & 0o111:
        raise ValueError("Missing executable DSM CGI bridge")
    if inner["ui/api.cgi"][0] != inner["bin/hc620-manager"][0]:
        raise ValueError("CGI bridge binary mismatch")
    for name in ("preinst", "postinst", "preuninst", "preupgrade", "postupgrade", "start-stop-status"):
        content, mode = outer["scripts/" + name]
        if not mode & 0o111:
            raise ValueError(f"Non executable script: {name}")
        subprocess.run(["sh", "-n"], input=content, check=True)
    for name in ("hc620-sa6400", "hc620-sa6400-direct"):
        subprocess.run(["sh", "-n"], input=inner["runtime/" + name][0], check=True)
    for name in ("bin/hc620-manager", "modules/hc620-sd.ko", "modules/dm-hc620-zoned.ko"):
        data, _ = inner[name]
        if data[:4] != b"\x7fELF" or int.from_bytes(data[18:20], "little") != 62:
            raise ValueError(f"Expected x86_64 ELF: {name}")
    sums = inner["modules/SHA256SUMS"][0].decode().splitlines()
    driver = inner["modules/hc620-sd.ko"][0]
    if build >= 42 and b"hc620_probe=type_zbc\0" not in driver:
        raise ValueError("Missing vendor-independent TYPE_ZBC driver")
    if b"HSH721414ALE6M4 " in driver:
        raise ValueError("hc620-sd.ko still contains the M4-only probe filter")
    for line in sums:
        digest, name = line.split()
        if hashlib.sha256(inner["modules/" + name][0]).hexdigest() != digest:
            raise ValueError(f"Invalid module checksum: {name}")
    bundle = unpack(inner["bootstrap/root-service.tar.gz"][0])
    manifest = {}
    for line in bundle["SHA256SUMS"][0].decode().splitlines():
        digest, name = line.split("  ", 1)
        if name in manifest:
            raise ValueError(f"Duplicate bootstrap checksum: {name}")
        manifest[name] = digest
    if set(manifest) != set(bundle) - {"SHA256SUMS"}:
        raise ValueError("Incomplete bootstrap checksum manifest")
    for name, digest in manifest.items():
        if hashlib.sha256(bundle[name][0]).hexdigest() != digest:
            raise ValueError(f"Invalid bootstrap checksum: {name}")
    for name in ("bin/hc620-manager", "modules/hc620-sd.ko", "modules/dm-hc620-zoned.ko",
                 "modules/target.env", "runtime/hc620-sa6400", "runtime/hc620-sa6400-direct",
                 "units/hc620-manager.service", "units/hc620-manager-guard.service"):
        if bundle[name][0] != inner[name][0]:
            raise ValueError(f"Bootstrap and package differ: {name}")
    if build >= 37:
        initializer = "runtime/initialize-dmz.py"
        source = bundle[initializer][0]
        if source != inner[initializer][0] or b"--fingerprint" not in source or b"--serial" not in source:
            raise ValueError("Missing or mismatched guarded initializer")
        if build >= 44 and (b"--force-foreign" not in source or
                            b"--force-foreign" not in bundle["bin/hc620-manager"][0] or
                            b'id="force-confirm"' not in inner["ui/index.html"][0] or
                            b"forceConfirm" not in inner["ui/hc620-manager.js"][0]):
            raise ValueError("Incomplete forced format confirmation flow")
        compile(source, initializer, "exec")
    for name in ("install.sh", "upgrade.sh", "uninstall.sh"):
        subprocess.run(["sh", "-n"], input=bundle[name][0], check=True)
    if 17 <= build <= 25:
        for data, required in (
            (outer["scripts/preuninst"][0], [b"check-clean", b"UPGRADE", b"SYNOPKG_TEMP_LOGFILE"]),
            (bundle["uninstall.sh"][0], [b"remove-service --local-confirm"]),
            (inner["ui/index.html"][0], [b'id="remove-service"', b'id="removal-dialog"']),
            (inner["ui/hc620-manager.js"][0], [b"preview-removal", b'Action:"remove"']),
            (inner["bin/hc620-manager"][0], [b"main.serviceResidue", b"main.removalCLI", b"main.removeOverSSH"]),
        ):
            if not all(part in data for part in required):
                raise ValueError(f"Incomplete two-step removal support: {required}")
    app_config = json.loads(inner["ui/config"][0])
    app = app_config[".url"][info["dsmappname"]]
    if build >= 41:
        title = app.get("title")
        desc = app.get("desc")
        if not title or info.get("displayname") != title or f"<title>{title}</title>" not in html:
            raise ValueError("Package Center, desktop and window titles must match")
        if not desc or info.get("description") != desc or info.get("description_chs") != desc:
            raise ValueError("Package Center and desktop descriptions must match")
    expected_url = f"/webman/3rdparty/{info['package']}/index.html"
    if build >= 36:
        expected_url += f"?v={build}"
    if app.get("url") != expected_url or "ui/index.html" not in inner:
        raise ValueError(f"DSM desktop URL must be {expected_url}")
    for name in ("ui/config", "ui/index.html", "ui/hc620-manager.js", "ui/hc620-manager.css"):
        if name not in inner:
            raise ValueError(f"Missing UI file: {name}")
    if 20 <= build <= 25:
        cards = re.split(r'<div class="stat(?: [^"]*)?">', html)[1:]
        if (len(cards) != 4
                or 'id="service-state"' not in cards[0]
                or not all(key in cards[1] for key in ('id="total"', 'id="mounted"'))
                or 'data-tab="activity"' in html or 'id="activity-view"' in html):
            raise ValueError("Unexpected disk summary layout")
    verify_ui(inner)
    print(f"OK {path.name} ({info['version']}, {info['arch']})")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("packages", nargs="+", type=Path)
    for package in parser.parse_args().packages:
        verify(package)
