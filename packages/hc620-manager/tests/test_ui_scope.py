from pathlib import Path
import runpy
import unittest

ROOT = Path(__file__).resolve().parents[1]
verify = runpy.run_path(str(ROOT / "verify-spk.py"))["verify_ui"]


class ScopeTest(unittest.TestCase):
    def setUp(self):
        self.ui = {"ui/" + f.name: (f.read_bytes(), 0) for f in (ROOT / "server/web").iterdir()}

    def test_current(self):
        verify(self.ui)

    def test_implicit_desktop_stylesheet(self):
        self.ui["ui/style.css"] = (b"td{padding:14px}", 0)
        with self.assertRaises(ValueError):
            verify(self.ui)

    def test_leak_in_media_or_comma_list(self):
        for css in (b"html#hc620-manager th, td{padding:14px}", b"@media(max-width:600px){*{margin:0}}"):
            self.ui["ui/hc620-manager.css"] = (css, 0)
            with self.assertRaises(ValueError):
                verify(self.ui)
