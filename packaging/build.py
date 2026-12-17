#!/usr/bin/env python3
"""Build standalone OpenWrt opkg archives from a local Go toolchain."""
import argparse
import gzip
import hashlib
import io
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = "luci-app-control-room"
VERSION = "2.0.0~rc1-1"
TARGETS = {"aarch64_generic": "arm64", "aarch64_cortex-a53": "arm64", "x86_64": "amd64"}
CONFIG = "etc/config/controlroom"


def archive(files, epoch, directories=()):
    """Make an ordered, root-owned tar.gz, independent of host mode and clock."""
    stream = io.BytesIO()
    dirs = set(directories)
    for name in files:
        dirs.update(str(p) for p in Path(name).parents if str(p) != ".")
    with gzip.GzipFile(fileobj=stream, mode="wb", mtime=epoch) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.USTAR_FORMAT) as tar:
            for path in sorted(dirs):
                info = tarfile.TarInfo("./" + path)
                info.type = tarfile.DIRTYPE
                info.mode = 0o700 if path == "etc/controlroom" else 0o755
                info.mtime = epoch
                tar.addfile(info)
            for path, (mode, content) in files.items():
                info = tarfile.TarInfo("./" + path)
                info.mode, info.size, info.mtime = mode, len(content), epoch
                tar.addfile(info, io.BytesIO(content))
    return stream.getvalue()


def package(arch, binary, epoch):
    def asset(name):
        return (ROOT / "packaging" / name).read_bytes()

    payload = {
        CONFIG: (0o600, asset("config")),
        "etc/init.d/controlroom": (0o755, asset("init")),
        "usr/libexec/rpcd/controlroom": (0o755, binary),
        f"usr/share/licenses/{PACKAGE}/LICENSE": (0o644, (ROOT / "LICENSE").read_bytes()),
        f"usr/share/luci/menu.d/{PACKAGE}.json": (0o644, asset("menu.json")),
        f"usr/share/rpcd/acl.d/{PACKAGE}.json": (0o644, asset("acl.json")),
        "www/luci-static/resources/view/control-room.js":
            (0o644, (ROOT / "ui/control-room.js").read_bytes()),
    }
    installed = sum(len(content) for _, content in payload.values())
    control = f"""Package: {PACKAGE}
Version: {VERSION}
Architecture: {arch}
Depends: luci-base, rpcd, uci, ca-bundle
Section: luci
Priority: optional
License: MIT
Installed-Size: {installed}
Description: Control Room for a local Mihomo instance
"""
    # default_postinst and default_prerm handle init scripts on OpenWrt.
    metadata = {
        "control": (0o644, control.encode()),
        "conffiles": (0o644, f"/{CONFIG}\n".encode()),
        "postinst": (0o755, asset("postinst")),
        "postinst-pkg": (0o755, asset("reload")),
        "prerm": (0o755, asset("prerm")),
        "postrm": (0o755, asset("reload")),
    }
    return archive({
        "debian-binary": (0o644, b"2.0\n"),
        "control.tar.gz": (0o644, archive(metadata, epoch)),
        "data.tar.gz": (0o644, archive(payload, epoch, ["etc/controlroom"])),
    }, epoch)


def build(arch, epoch):
    env = dict(os.environ, GOOS="linux", GOARCH=TARGETS[arch], CGO_ENABLED="0",
               GOAMD64="v1", GOARM64="v8.0", GOFLAGS="", GOENV="off",
               GOWORK="off", GOPROXY="off", GOTOOLCHAIN="local")
    with tempfile.TemporaryDirectory() as tmp:
        target = Path(tmp) / "controlroom"
        subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-mod=readonly",
                        "-ldflags=-s -w -buildid=", "-o", target, "./backend"],
                       env=env, cwd=ROOT, check=True)
        return package(arch, target.read_bytes(), epoch)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--arch", action="append", choices=TARGETS, required=True)
    parser.add_argument("--out", type=Path, default=ROOT / "dist")
    args = parser.parse_args()
    epoch = int(os.environ.get("SOURCE_DATE_EPOCH", "0"))
    args.out.mkdir(parents=True, exist_ok=True)
    checksums = []
    for arch in sorted(set(args.arch)):
        ipk = build(arch, epoch)
        # GitHub normalizes tildes in asset names. Keep the opkg version inside the package.
        filename_version = VERSION.replace("~", ".")
        path = args.out / f"{PACKAGE}_{filename_version}_{arch}.ipk"
        path.write_bytes(ipk)
        checksums.append(f"{hashlib.sha256(ipk).hexdigest()}  {path.name}\n")
        print(path)
    (args.out / "SHA256SUMS").write_text("".join(checksums), encoding="ascii")


if __name__ == "__main__":
    main()
