"""Exercise the installer function under set -u without running the installer."""
import os
from pathlib import Path
import subprocess
import unittest


class MemoryTuning(unittest.TestCase):
    def test_independent_overrides(self):
        script = (Path(__file__).resolve().parents[1] / "install.sh").read_text()
        start = script.index("compute_mem_tuning() {")
        function = script[start:script.index("\n}", start) + 2]
        cases = [
            ("", "", "96MiB 50 144M 217M"),
            ("80MiB", "", "80MiB 50 120M 217M"),
            ("", "75", "96MiB 75 144M 217M"),
            ("80MiB", "75", "80MiB 75 120M 217M"),
            ("off", "", "off 50 infinity infinity"),
        ]
        for limit, gc, expected in cases:
            with self.subTest(limit=limit, gc=gc):
                env = {"PATH": os.environ["PATH"]}
                if limit:
                    env["THREE_M_UI_GOMEMLIMIT"] = limit
                if gc:
                    env["THREE_M_UI_GOGC"] = gc
                command = "set -eu\nawk() { echo 262144; }\nsay() { :; }\n" + function
                command += '\ncompute_mem_tuning\necho "$PANEL_GOMEMLIMIT $PANEL_GOGC $PANEL_MEMORYHIGH $PANEL_MEMORYMAX"'
                result = subprocess.check_output(["sh", "-c", command], env=env, text=True)
                self.assertEqual(result.strip(), expected)

    def test_memory_high_stays_below_memory_max(self):
        script = (Path(__file__).resolve().parents[1] / "install.sh").read_text()
        start = script.index("compute_mem_tuning() {")
        function = script[start:script.index("\n}", start) + 2]
        cases = [
            (150 * 1024, "", "107M 127M"),
            (280 * 1024, "", "202M 238M"),
            (256 * 1024, "200MiB", "184M 217M"),
        ]
        for kb, limit, expected in cases:
            with self.subTest(kb=kb, limit=limit):
                env = {"PATH": os.environ["PATH"]}
                if limit:
                    env["THREE_M_UI_GOMEMLIMIT"] = limit
                command = "set -eu\nawk() { echo %d; }\nsay() { :; }\n" % kb + function
                command += '\ncompute_mem_tuning\necho "$PANEL_MEMORYHIGH $PANEL_MEMORYMAX"'
                result = subprocess.check_output(["sh", "-c", command], env=env, text=True)
                self.assertEqual(result.strip(), expected)
                high, hard = result.strip().split()
                self.assertLessEqual(int(high.rstrip("M")), int(hard.rstrip("M")))
