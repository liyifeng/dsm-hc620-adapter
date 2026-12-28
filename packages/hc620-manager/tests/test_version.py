from pathlib import Path
import runpy
import unittest

PACKAGE = Path(__file__).resolve().parents[1]
builder = runpy.run_path(str(PACKAGE / "build-spk.py"))
package_version = builder["package_version"]
parse_build = runpy.run_path(str(PACKAGE / "verify-spk.py"))["parse_build"]


class VersionTest(unittest.TestCase):
    def test_build_and_iteration_are_independent(self):
        self.assertEqual(package_version("1.0.3", 42), "1.0.3-0042")
        self.assertEqual(package_version("1.0.3", 43), "1.0.3-0043")
        self.assertEqual(package_version("1.1.0", 43), "1.1.0-0043")
        self.assertEqual(parse_build("1.0.3-0042"), 42)
        self.assertEqual(parse_build("1.1.0-0043"), 43)

    def test_archived_packages(self):
        self.assertEqual(parse_build("1.0.41-0001"), 41)
        self.assertEqual(parse_build("1.0.42-0001"), 42)

    def test_invalid_format(self):
        for version in ["1.0.3", "1.0.3-42", "1.0.3-0000", "1.0-0042", "1.0.3-10000"]:
            with self.assertRaises(ValueError):
                parse_build(version)
        for build in (0, -1, 10000):
            with self.assertRaises(ValueError):
                package_version("1.0.3", build)
