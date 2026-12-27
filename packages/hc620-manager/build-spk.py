#!/usr/bin/env python3
"""Build a DSM SPK for one compiled HC620 target."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
DEST = "/usr/local/lib/hc620-manager"
RELEASE = 38


def archive(directory, compressed):
    stream = io.BytesIO()
    with tarfile.open(fileobj=stream, mode="w:gz" if compressed else "w") as tar:
        for path in sorted(directory.rglob("*")):
            if path.is_symlink():
                raise ValueError(f"Unexpected symlink: {path}")
            info = tar.gettarinfo(str(path), str(path.relative_to(directory)))
            info.uid = info.gid = 0
            info.uname = info.gname = "root"
            if path.is_file():
                with path.open("rb") as file:
                    tar.addfile(info, file)
            else:
                tar.addfile(info)
    return stream.getvalue()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", type=Path, required=True)
    parser.add_argument("--modules", type=Path, required=True)
    parser.add_argument("--output", type=Path, default=ROOT / "build/spk")
    args = parser.parse_args()
    target, modules = args.target.resolve(), args.modules.resolve()
    profile = dict(line.split("=", 1) for line in (target / "target.env").read_text().splitlines()
                   if "=" in line and not line.startswith("#"))
    if profile["CPU_ARCH"] != "x86_64":
        raise ValueError("Only x86_64 targets are currently supported")
    cpu_arch = profile["CPU_ARCH"].lower()
    if cpu_arch in ("x86_64", "amd64"):
        filename_arch = "x64"
    elif cpu_arch == "aarch64" or cpu_arch.startswith("arm"):
        filename_arch = "arm"
    else:
        raise ValueError(f"Unsupported filename architecture: {profile['CPU_ARCH']}")
    if (modules / "target.env").read_bytes() != (target / "target.env").read_bytes():
        raise ValueError("Module target mismatch")
    names = ("hc620-sd.ko", "dm-hc620-zoned.ko")
    driver = (modules / "hc620-sd.ko").read_bytes()
    if b"HSH721414ALE6M4 " in driver:
        raise ValueError("hc620-sd.ko still contains the M4-only probe filter; rebuild modules from the TYPE_ZBC source")
    sums = "".join(f"{hashlib.sha256((modules / n).read_bytes()).hexdigest()}  {n}\n" for n in names)
    if sums != (modules / "SHA256SUMS").read_text():
        raise ValueError("Module checksum mismatch")
    args.output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="hc620-spk-") as temp:
        stage = Path(temp)
        payload = stage / "payload"
        outer = stage / "outer"
        for folder in ("bin", "runtime", "modules", "units"):
            (payload / folder).mkdir(parents=True)
        outer.mkdir()
        env = dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0")
        subprocess.run(["go", "build", "-trimpath", "-ldflags=-s -w", "-o",
                        str(payload / "bin/hc620-manager"), "."],
                       cwd=HERE / "server", env=env, check=True)
        helper = (target / "runtime/hc620-sa6400").read_text()
        helper = "\n".join(f"MODULE_DIR={DEST}/modules" if line.startswith("MODULE_DIR=") else line
                           for line in helper.splitlines()) + "\n"
        direct = (target / "runtime/hc620-sa6400-direct").read_text()
        direct = direct.replace("/usr/local/etc/hc620-sa6400.installer/volumes",
                                "/usr/local/etc/hc620-manager/volumes")
        direct = direct.replace("/usr/local/sbin/hc620-sa6400", DEST + "/runtime/hc620-sa6400")
        for name, content in (("hc620-sa6400", helper), ("hc620-sa6400-direct", direct)):
            path = payload / "runtime" / name
            path.write_text(content)
            path.chmod(0o755)
        shutil.copyfile(target / "tools/initialize-dmz.py", payload / "runtime/initialize-dmz.py")
        for name in (*names, "target.env", "SHA256SUMS"):
            shutil.copyfile(modules / name, payload / "modules" / name)
        shutil.copytree(HERE / "spk/units", payload / "units", dirs_exist_ok=True)
        shutil.copytree(HERE / "spk/ui/images", payload / "ui/images")
        # DSM caches the desktop entry independently of its script and CSS.
        config = json.loads((HERE / "spk/ui/config").read_text())
        config[".url"]["com.hc620.manager"]["url"] += f"?v={RELEASE}"
        (payload / "ui/config").write_text(json.dumps(config, indent=2) + "\n")
        for name in ("index.html", "hc620-manager.js", "hc620-manager.css", "icon.png"):
            source = HERE / "server/web" / name
            destination = payload / "ui" / name
            if name == "index.html":
                html = source.read_text().replace('hc620-manager.css?v=24', f'hc620-manager.css?v={RELEASE}')
                html = html.replace('hc620-manager.js?v=24', f'hc620-manager.js?v={RELEASE}')
                destination.write_text(html)
            else:
                shutil.copyfile(source, destination)
        shutil.copyfile(payload / "bin/hc620-manager", payload / "ui/api.cgi")
        (payload / "ui/api.cgi").chmod(0o755)
        shutil.copytree(HERE / "spk/port_conf", payload / "port_conf")
        shutil.copytree(target / "kernel", payload / "source/kernel")
        shutil.copytree(HERE / "server", payload / "source/manager")
        shutil.copyfile(target / "target.env", payload / "source/target.env")
        root_bundle = stage / "root-service"
        root_bundle.mkdir()
        for folder in ("bin", "runtime", "modules", "units"):
            shutil.copytree(payload / folder, root_bundle / folder)
        shutil.copytree(HERE / "spk/root-service", root_bundle, dirs_exist_ok=True)
        shutil.copyfile(target / "target.env", root_bundle / "target.env")
        for script in root_bundle.glob("*.sh"):
            script.chmod(0o755)
        sums = []
        for file in sorted(root_bundle.rglob("*")):
            if file.is_file():
                sums.append(f"{hashlib.sha256(file.read_bytes()).hexdigest()}  {file.relative_to(root_bundle)}\n")
        (root_bundle / "SHA256SUMS").write_text("".join(sums))
        (payload / "bootstrap").mkdir()
        (payload / "bootstrap/root-service.tar.gz").write_bytes(archive(root_bundle, True))
        for name in ("LICENSE", "NOTICE.md"):
            shutil.copyfile(ROOT / name, payload / "source" / name)
        shutil.copytree(HERE / "spk/scripts", outer / "scripts")
        for path in (outer / "scripts").iterdir():
            path.chmod(0o755)
        shutil.copyfile(target / "target.env", outer / "scripts/target.env")
        (outer / "scripts/target.env").chmod(0o644)
        (outer / "conf").mkdir()
        shutil.copyfile(HERE / "spk/privilege.json", outer / "conf/privilege")
        shutil.copyfile(HERE / "spk/resource.json", outer / "conf/resource")
        for name in ("PACKAGE_ICON.PNG", "PACKAGE_ICON_256.PNG"):
            shutil.copyfile(HERE / "spk" / name, outer / name)
        package = archive(payload, True)
        (outer / "package.tgz").write_bytes(package)
        info = {
            "package": "HC620Manager", "version": f"1.0.{RELEASE}-0001",
            "displayname": "HC620 Manager", "description": "HC620 SATA mount manager",
            "description_enu": "Manage HC620 SATA mounts and automatic mounting.",
            "description_chs": "管理 HC620 SATA 挂载和开机自动挂载。",
            "maintainer": "地瓜真好吃", "maintainer_url": "https://github.com/liyifeng/dsm-hc620-adapter",
            "arch": profile["DSM_PLATFORM"],
            "os_min_ver": profile["DSM_SERIES"] + "-" + profile["DSM_BUILD"], "dsmuidir": "ui",
            "dsmappname": "com.hc620.manager", "thirdparty": "yes", "ctl_stop": "yes",
            "checksum": hashlib.md5(package).hexdigest(),
        }
        (outer / "INFO").write_text("".join(f'{k}="{v}"\n' for k, v in info.items()))
        name = f"HC620Manager-{profile['DSM_VERSION']}-{profile['DSM_BUILD']}-{profile['DSM_UPDATE']}-{filename_arch}-r{RELEASE}.spk"
        destination = args.output / name
        destination.write_bytes(archive(outer, False))
        # The root-service archive is embedded in the SPK; remove any sidecar
        # left by an earlier build of the same package.
        (args.output / name.replace(".spk", "-root-service.tar.gz")).unlink(missing_ok=True)
        print(destination)


if __name__ == "__main__":
    main()
