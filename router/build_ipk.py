#!/usr/bin/env python3
"""Build a standard OpenWrt/iStoreOS .ipk package for luci-app-fishline."""

import argparse
import io
import os
import tarfile
import time


def add_bytes(tf: tarfile.TarFile, arcname: str, data: bytes, mode: int, mtime: int) -> None:
    info = tarfile.TarInfo(name=arcname)
    info.size = len(data)
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = mtime
    tf.addfile(info, io.BytesIO(data))


def add_dir(tf: tarfile.TarFile, arcname: str, mtime: int) -> None:
    info = tarfile.TarInfo(name=arcname)
    info.type = tarfile.DIRTYPE
    info.mode = 0o755
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = mtime
    tf.addfile(info)


def read_lf(path: str, binary: bool = False) -> bytes:
    with open(path, "rb") as f:
        data = f.read()
    return data if binary else data.replace(b"\r\n", b"\n")


def build_ipk(binary_path: str, rootfs_dir: str, out_path: str, version: str, arch: str) -> None:
    mtime = int(time.time())

    # 1. Build data.tar.gz
    data_buf = io.BytesIO()
    seen_dirs: set[str] = set()
    installed_bytes = 0

    def ensure_parents(tf: tarfile.TarFile, rel: str) -> None:
        parts = rel.strip("/").split("/")[:-1]
        cur = "."
        for p in parts:
            cur = f"{cur}/{p}"
            if cur not in seen_dirs:
                seen_dirs.add(cur)
                add_dir(tf, cur + "/", mtime)

    with tarfile.open(fileobj=data_buf, mode="w:gz", format=tarfile.GNU_FORMAT) as dtf:
        add_dir(dtf, "./", mtime)

        # Static daemon binary
        bin_bytes = read_lf(binary_path, binary=True)
        ensure_parents(dtf, "usr/bin/fishline-routerd")
        add_bytes(dtf, "./usr/bin/fishline-routerd", bin_bytes, 0o755, mtime)
        installed_bytes += len(bin_bytes)

        # Static OpenWrt/LuCI overlay files
        for root, _, files in os.walk(rootfs_dir):
            for fn in sorted(files):
                full = os.path.join(root, fn)
                rel = os.path.relpath(full, rootfs_dir).replace("\\", "/")
                is_exec = rel.startswith("etc/init.d/") or rel.startswith("etc/hotplug.d/") or rel.startswith("usr/bin/") or rel.startswith("usr/libexec/")
                raw = read_lf(full, binary=False)
                ensure_parents(dtf, rel)
                add_bytes(dtf, "./" + rel, raw, 0o755 if is_exec else 0o644, mtime)
                installed_bytes += len(raw)

        # Ensure /etc/fishline/profiles exists
        for d in ("./etc/fishline", "./etc/fishline/profiles"):
            if d not in seen_dirs:
                seen_dirs.add(d)
                add_dir(dtf, d + "/", mtime)

    data_tar_gz = data_buf.getvalue()

    # 2. Build control.tar.gz
    control_txt = (
        f"Package: luci-app-fishline\n"
        f"Version: {version}-1\n"
        f"Architecture: {arch}\n"
        f"Maintainer: FFreshFish <https://github.com/FFreshFish/FishLine>\n"
        f"Section: luci\n"
        f"Category: LuCI\n"
        f"Priority: optional\n"
        f"Depends: libc, luci-base\n"
        f"Installed-Size: {installed_bytes // 1024}\n"
        f"Description: FishLine Side-Router Plugin for OpenWrt/iStoreOS — Multi-provider aggregation, FishLine route groups & region filters, KWall broadband silent guardrails & smart scheduling, Bettbox 12-module toolbox, Scamalytics IP risk, and zero-downtime Mihomo/OpenClash coexistence.\n"
    ).encode("utf-8")

    conffiles_txt = b"/etc/config/fishline\n"

    postinst_sh = (
        "#!/bin/sh\n"
        "[ -n \"${IPKG_INSTROOT}\" ] && exit 0\n"
        "rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache/\n"
        "chmod 755 /usr/bin/fishline-routerd /etc/init.d/fishline\n"
        "/etc/init.d/rpcd reload >/dev/null 2>&1 || true\n"
        "/etc/init.d/fishline enable >/dev/null 2>&1 || true\n"
        "/etc/init.d/fishline restart >/dev/null 2>&1 || true\n"
        "exit 0\n"
    ).encode("utf-8")

    prerm_sh = (
        "#!/bin/sh\n"
        "[ -n \"${IPKG_INSTROOT}\" ] && exit 0\n"
        "/etc/init.d/fishline stop >/dev/null 2>&1 || true\n"
        "/etc/init.d/fishline disable >/dev/null 2>&1 || true\n"
        "exit 0\n"
    ).encode("utf-8")

    ctrl_buf = io.BytesIO()
    with tarfile.open(fileobj=ctrl_buf, mode="w:gz", format=tarfile.GNU_FORMAT) as ctf:
        add_bytes(ctf, "./control", control_txt, 0o644, mtime)
        add_bytes(ctf, "./conffiles", conffiles_txt, 0o644, mtime)
        add_bytes(ctf, "./postinst", postinst_sh, 0o755, mtime)
        add_bytes(ctf, "./prerm", prerm_sh, 0o755, mtime)
    control_tar_gz = ctrl_buf.getvalue()

    # 3. Assemble outer .ipk (OpenWrt standard gzipped tar container)
    os.makedirs(os.path.dirname(os.path.abspath(out_path)), exist_ok=True)
    with tarfile.open(out_path, mode="w:gz", format=tarfile.GNU_FORMAT) as outer:
        add_bytes(outer, "./debian-binary", b"2.0\n", 0o644, mtime)
        add_bytes(outer, "./data.tar.gz", data_tar_gz, 0o644, mtime)
        add_bytes(outer, "./control.tar.gz", control_tar_gz, 0o644, mtime)

    print(f"Built {out_path} ({os.path.getsize(out_path) / (1024 * 1024):.2f} MB)")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--binary", required=True)
    ap.add_argument("--rootfs", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--version", default="0.1.6")
    ap.add_argument("--arch", default="x86_64")
    args = ap.parse_args()
    build_ipk(args.binary, args.rootfs, args.out, args.version, args.arch)


if __name__ == "__main__":
    main()
