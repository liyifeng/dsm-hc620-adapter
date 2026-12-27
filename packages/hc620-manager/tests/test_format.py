"""Safety tests for the bundled initializer. No device files are opened."""
import hashlib
import io
import os
from pathlib import Path
import runpy
import stat
import sys
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

ROOT = Path(__file__).resolve().parents[3]
SCRIPTS = sorted((ROOT / "versions").glob("*/x86_64/*/*/tools/initialize-dmz.py"))


class InitializerTest(unittest.TestCase):
    def test_same_guard_in_all_profiles(self):
        self.assertEqual(len(SCRIPTS), 4)
        self.assertEqual(len({p.read_bytes() for p in SCRIPTS}), 1)

    def test_refuse_before_reset_or_write(self):
        for case, expected in [
            ("serial", "identity"), ("content", "contents changed"),
            ("occupied", "in use"), ("metadata", "Existing dm-zoned"),
            ("dirty", "written sequential zones"),
        ]:
            with self.subTest(case=case):
                self.simulate(case, expected)

    def simulate(self, case, expected):
        main = runpy.run_path(str(SCRIPTS[0]))["main"]
        serial, wwid = "DEMO1234", "naa.demo"
        props = dict(vendor="HGST", model="HSH721414ALE6M0", type="20",
                     size="27344764928", logical_block_size="512", ro="0", wwid=wwid)
        def read(path, mode="r"):
            if mode=="rb":
                return io.BytesIO(bytes(4) + serial.encode())
            if path.endswith("/dev"):
                return io.StringIO("21:2" if "scsi_generic" in path else "249:16")
            return io.StringIO(props[Path(path).name])
        host = Mock()
        host.path = Mock(wraps=os.path)
        host.path.isdir.return_value = False
        host.path.exists.return_value = True
        host.O_RDONLY, host.O_RDWR, host.O_EXCL, host.O_NOFOLLOW = 0, 2, 128, 256
        host.open.side_effect = [2, 3]
        host.listdir.side_effect = lambda p: ["sg2"] if p.endswith("scsi_generic") else (["dm-1"] if case=="occupied" else [])
        host.fstat.side_effect = lambda fd: SimpleNamespace(st_rdev=fd, st_mode=stat.S_IFCHR if fd==2 else stat.S_IFBLK)
        host.major.side_effect = lambda fd: 21 if fd==2 else 249
        host.minor.side_effect = lambda fd: 2 if fd==2 else 16
        host.pread.return_value = b"DBZD"+bytes(4092) if case=="metadata" else bytes(4096)
        reset, write = Mock(), Mock()
        def report(fd, capacity):
            return [(i*524288,524288,0,1,0) if i<524 else
                    (i*524288,524288,i*524288+8,2,4) for i in range(52156)]
        fp = hashlib.sha256(bytes(6*4096)).hexdigest()
        argv = ["init","--disk","/dev/hc620_1","--wwid",wwid,"--serial",
                "WRONG" if case=="serial" else serial,"--fingerprint",
                "0"*64 if case=="content" else fp,"--reset","--write"]
        with patch.dict(main.__globals__, os=host, open=read, report_zones=report,
                        reset_zone=reset, pwrite_all=write, print=Mock()), patch.object(sys,"argv",argv):
            with self.assertRaisesRegex(SystemExit,expected):
                main()
            reset.assert_not_called()
            write.assert_not_called()


if __name__=="__main__":
    unittest.main()
