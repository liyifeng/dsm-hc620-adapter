"""Safety tests for the bundled initializer. No device files are opened."""
import hashlib
import io
import os
from pathlib import Path
import runpy
import stat
import struct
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
            ("ordinary", "TYPE_ZBC"), ("capacity", "disagrees with sysfs"),
            ("changed", "geometry changed"), ("bad_zone", "zone geometry"),
            ("offline", "offline zones"),
        ]:
            with self.subTest(case=case):
                self.simulate(case, expected, logical=4096)
        self.simulate("unsupported", "Logical block size", logical=520)

    def test_metadata_independent_of_logical_block_size(self):
        for count, copies, chunks, maps in [(52156, 2, 52136, 102),
                                             (16384, 1, 16366, 32),
                                             (81920, 3, 81898, 160)]:
            results = [self.simulate("clean", None, logical, count) for logical in (512, 4096)]
            self.assertEqual(results[0], results[1])
            self.assertEqual(sorted(results[0]), [0, copies * 256 * 1024**2])
            for offset, data in results[0].items():
                self.assertEqual(struct.unpack_from("<QIIIII", data, 16),
                                 (offset // 4096, 1 + maps + count*2, 16, chunks, maps, count*2))

    def test_force_requires_foreign_layout_and_current_fingerprint(self):
        for logical in (512, 4096):
            for case in ("f2fs", "foreign"):
                self.simulate(case, "forced format confirmation", logical, count=1024)
                copies = self.simulate(case, None, logical, count=1024, force=True)
                self.assertEqual(sorted(copies), [0, 256 * 1024**2])
            for case, error in [("clean", "forced format confirmation"), ("metadata", "Existing dm-zoned"),
                                ("occupied", "in use"), ("serial", "identity"), ("content", "contents changed")]:
                self.simulate(case, error, logical, count=1024, force=True)

    def test_native_crc_matches_go_classification(self):
        native = runpy.run_path(str(SCRIPTS[0]))["native_zoned_header"]
        header = bytearray(4096)
        header[64:72] = b"_BHRfS_M"
        struct.pack_into("<Q", header, 48, 65536)
        struct.pack_into("<Q", header, 136, 1)
        struct.pack_into("<Q", header, 188, 0x1341)
        # CRC32C of the same native header used in Go's TestFormatLayout.
        struct.pack_into("<I", header, 0, 0x274cdff9)
        self.assertTrue(native(header))
        header[0] ^= 1
        self.assertFalse(native(header))

    def test_report_and_reset_use_native_lbas(self):
        mod = runpy.run_path(str(SCRIPTS[0]))
        report, reset = mod["report_zones"], mod["reset_zone"]
        for logical in (512, 4096):
            length = 256 * 1024**2 // logical
            calls = []
            def sg(fd, cdb, direction, data=None):
                lba = struct.unpack_from(">Q", cdb, 2)[0]
                calls.append((cdb[0], cdb[1], lba))
                if data:
                    packet = bytearray(128)
                    struct.pack_into(">I", packet, 0, 64)
                    struct.pack_into(">QQQ", packet, 72, length, lba, lba)
                    return packet
            with patch.dict(report.__globals__, sg_cmd=sg):
                zones = report(2, 2 * length)
                reset(2, zones[1][0])
                self.assertEqual(calls, [(0x95, 0, 0), (0x95, 0, length), (0x94, 4, length)])

    def simulate(self, case, expected, logical=512, count=52156, force=False):
        main = runpy.run_path(str(SCRIPTS[0]))["main"]
        serial, wwid = "DEMO1234", "naa.demo"
        # No vendor or model files. Accessing either would fail the test.
        props = dict(type="0" if case=="ordinary" else "20", size=str(count*524288),
                     logical_block_size=str(logical), ro="0", wwid=wwid)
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
        header = bytearray(4096)
        if case=="metadata":
            header[:4] = b"DBZD"
        elif case=="f2fs":
            struct.pack_into("<I", header, 1024, 0xf2f52010)
        elif case=="foreign":
            header[256] = 42
        host.pread.side_effect = lambda fd, length, off: bytes(header) if off==0 else bytes(length)
        reset, write = Mock(), Mock()
        length = 256 * 1024**2 // logical
        def sg(fd, cdb, direction, size):
            self.assertEqual((bytes(cdb[:2]), size), (b"\x9e\x10", 32))
            return struct.pack(">QI20x", count*length-1, 512 if case=="capacity" else logical)
        def report(fd, capacity):
            self.assertEqual(capacity, count*length)
            if case=="changed":
                props["logical_block_size"]="512"
            if case=="bad_zone":
                return [(0,capacity,0,1,0)]
            return [(i*length,length,0,1,0) if i<524 else
                    (i*length,length,i*length,2,1) if case=="clean" else
                    (i*length,length,i*length+8,2,15 if case=="offline" else 4) for i in range(count)]
        fp = hashlib.sha256(bytes(header)+bytes(5*4096)).hexdigest()
        argv = ["init","--disk","/dev/hc620_1","--wwid",wwid,"--serial",
                "WRONG" if case=="serial" else serial,"--fingerprint",
                "0"*64 if case=="content" else fp,"--reset","--write"]
        if force:
            argv.append("--force-foreign")
        with patch.dict(main.__globals__, os=host, open=read, report_zones=report, sg_cmd=sg,
                        reset_zone=reset, pwrite_all=write, print=Mock()), patch.object(sys,"argv",argv):
            if expected is None:
                main()
                if force:
                    self.assertEqual(reset.call_count, count-524)
                    reset.assert_called_with(2, (count-1)*length)
                else:
                    reset.assert_not_called()
                host.fsync.assert_called_once_with(3)
                return {offset: bytes(data) for (_, data, offset), _kw in write.call_args_list
                        if data[:4] == b"DBZD"}
            with self.assertRaisesRegex(SystemExit,expected):
                main()
            reset.assert_not_called()
            write.assert_not_called()


if __name__=="__main__":
    unittest.main()
