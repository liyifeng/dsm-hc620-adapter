"""Check unprivileged package lifecycle without touching system services."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

SPK = Path(__file__).resolve().parents[1] / "spk"


class LifecycleTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(dir="/tmp")
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.trace = self.root / "trace"
        self.service = self.root / "root-service"
        for name in ("start-stop-status", "preuninst"):
            shutil.copyfile(SPK / "scripts" / name, self.root / name)
        (self.root / "common").write_text(
            f'BIN="{self.root}/client"\nROOT_SERVICE="{self.service}"\nWEB_PROTOCOL_MARKER="{self.root}/marker"\n')
        client = self.root / "client"
        client.write_text('#!/bin/sh\necho "$*" >> "$TRACE"\n[ "$1" != bootstrap-status ]\n')
        client.chmod(0o755)

    def run_script(self, name, arg, status=""):
        return subprocess.run(["/bin/sh", str(self.root / name), arg],
                              env=dict(os.environ, TRACE=str(self.trace), SYNOPKG_PKG_STATUS=status),
                              capture_output=True, text=True)

    def test_package_runs_without_root(self):
        privilege = json.loads((SPK / "privilege.json").read_text())
        self.assertEqual(privilege, {"defaults": {"run-as": "package"}})

    def test_start_stop_status(self):
        client = self.root / "client"
        client.write_text('#!/bin/sh\necho "$*" >> "$TRACE"\nexit 0\n')
        self.service.mkdir()
        (self.root / "marker").touch()
        for action in ("start", "stop", "status"):
            result = self.run_script("start-stop-status", action)
            self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.trace.read_text().splitlines(),
                         ["bootstrap-start", "bootstrap-status", "bootstrap-stop", "bootstrap-status"])

    def test_uninstall_requires_root_service_removal(self):
        self.service.mkdir()
        self.assertNotEqual(self.run_script("preuninst", "", "UNINSTALL").returncode, 0)
        self.assertEqual(self.run_script("preuninst", "", "UPGRADE").returncode, 0)
        self.service.rmdir()
        self.assertEqual(self.run_script("preuninst", "", "UNINSTALL").returncode, 0)

    def test_residue_blocks_and_explains_recovery(self):
        (self.root / "client").write_text("#!/bin/sh\nexit 1\n")
        result = self.run_script("preuninst", "", "UNINSTALL")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("卸载后台服务", result.stderr)
        self.assertEqual(self.run_script("preuninst", "", "UPGRADE").returncode, 0)

    def test_root_scripts_have_valid_shell_syntax(self):
        for script in (SPK / "root-service").glob("*.sh"):
            subprocess.run(["sh", "-n", str(script)], check=True)


if __name__ == "__main__":
    unittest.main()
