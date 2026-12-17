"""Inspect package contents without root, a router, or an unpack step."""
import io
import json
import shlex
import subprocess
import tarfile
import unittest

import build


class PackageTest(unittest.TestCase):
    def unpack(self, data):
        files, modes = {}, {}
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
            for entry in archive:
                self.assertEqual((entry.uid, entry.gid, entry.mtime), (0, 0, 42))
                self.assertTrue(entry.name.startswith("./"))
                self.assertNotIn("..", entry.name.split("/"))
                name = entry.name[2:]
                self.assertNotIn(name, modes)
                modes[name] = entry.mode
                if entry.isfile():
                    files[name] = archive.extractfile(entry).read()
                else:
                    self.assertTrue(entry.isdir())
        return files, modes

    def setUp(self):
        outer, _ = self.unpack(build.package("x86_64", b"binary", 42))
        self.control, self.permissions = self.unpack(outer["control.tar.gz"])
        self.data, self.modes = self.unpack(outer["data.tar.gz"])

    def test_opkg(self):
        for arch in ("aarch64_generic", "aarch64_cortex-a53", "x86_64"):
            with self.subTest(arch=arch):
                ipk = build.package(arch, b"binary", 42)
                self.assertEqual(ipk, build.package(arch, b"binary", 42))
                outer, _ = self.unpack(ipk)
                self.assertEqual(list(outer), ["debian-binary", "control.tar.gz", "data.tar.gz"])
                self.assertEqual(outer["debian-binary"], b"2.0\n")
                control, _ = self.unpack(outer["control.tar.gz"])
                fields = dict(line.split(": ", 1) for line in control["control"].decode().splitlines())
                self.assertEqual(fields["Architecture"], arch)
                self.assertEqual(fields["Package"], "luci-app-control-room")
                self.assertEqual(fields["License"], "MIT")
                self.assertEqual(int(fields["Installed-Size"]), sum(map(len, self.data.values())))

    def test_hooks(self):
        for name in ("postinst", "postinst-pkg", "prerm", "postrm"):
            self.assertEqual(self.permissions[name], 0o755)
            subprocess.run(["sh", "-n"], input=self.control[name], check=True)
        init = self.data["etc/init.d/controlroom"]
        self.assertIn(b"command /usr/libexec/rpcd/controlroom monitor", init)
        subprocess.run(["sh", "-n"], input=init, check=True)

    def test_payload_and_defaults(self):
        self.assertEqual(set(self.data), {
            "etc/config/controlroom", "etc/init.d/controlroom", "usr/libexec/rpcd/controlroom",
            "usr/share/licenses/luci-app-control-room/LICENSE",
            "usr/share/luci/menu.d/luci-app-control-room.json",
            "usr/share/rpcd/acl.d/luci-app-control-room.json",
            "www/luci-static/resources/view/control-room.js",
        })
        self.assertEqual(self.control["conffiles"], b"/etc/config/controlroom\n")
        self.assertEqual(self.modes["etc/controlroom"], 0o700)
        self.assertEqual(self.modes["etc/config/controlroom"], 0o600)
        self.assertEqual(self.modes["etc/init.d/controlroom"], 0o755)
        self.assertEqual(self.modes["usr/libexec/rpcd/controlroom"], 0o755)
        self.assertEqual(self.data["usr/libexec/rpcd/controlroom"], b"binary")
        config = self.data["etc/config/controlroom"].decode()
        options = dict(shlex.split(line)[1:] for line in config.splitlines()
                       if line.strip().startswith("option "))
        for key in ("probes", "allow_select", "allow_rules", "proxy_port"):
            self.assertEqual(options[key], "0")
        self.assertEqual(options["autopilot"], "")

    def test_luci_permissions(self):
        menu = json.loads(self.data["usr/share/luci/menu.d/luci-app-control-room.json"])
        page = menu["admin/services/control-room"]
        self.assertEqual(page["action"], {"type": "view", "path": "control-room"})
        self.assertEqual(page["depends"]["acl"], ["luci-app-control-room"])
        grants = json.loads(self.data["usr/share/rpcd/acl.d/luci-app-control-room.json"])
        self.assertEqual(list(grants), ["luci-app-control-room"])
        group = grants["luci-app-control-room"]
        self.assertEqual(group["read"], {"ubus": {"controlroom": ["status", "refresh"]}})
        self.assertEqual(group["write"], {"ubus": {"controlroom": ["select", "policy"]}})
