#!/usr/bin/env python3
"""Self-test for gen-content-bundle.py: which copy of a walk ships, and what stops it."""

from __future__ import annotations

import subprocess
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("gen-content-bundle.py")
NUMBERS = ".1.3.6.1.2.1.1.5.0 = STRING: sw-01\n"
NAMES = "SNMPv2-MIB::sysName.0 = STRING: sw-01\n"


class Bundle(unittest.TestCase):
    def setUp(self) -> None:
        home = tempfile.TemporaryDirectory()
        self.addCleanup(home.cleanup)
        self.home = Path(home.name)
        self.corpus = self.home / "walks" / "sanitized"
        self.write(self.corpus / "cisco/whole-01.walk", NUMBERS)

    def write(self, path: Path, text: str) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)

    def repaired(self, kind: str, place: str) -> Path:
        return self.home / "walks/repaired" / kind / "sanitized" / place

    def bundle(self) -> tuple[int, str, dict[str, str]]:
        out = self.home / "out.tar.gz"
        run = subprocess.run(
            [sys.executable, str(SCRIPT), "--corpus", str(self.corpus)]
            + ["--out", str(out), "--mode", "full"],
            capture_output=True,
            text=True,
            check=False,
        )
        shipped = {}
        if out.exists():
            with tarfile.open(out) as tar:
                for member in tar.getmembers():
                    if member.name.endswith(".walk"):
                        shipped[Path(member.name).name] = tar.extractfile(member).read().decode()
        return run.returncode, run.stderr, shipped

    def test_the_repaired_copy_ships(self) -> None:
        self.write(self.corpus / "cisco/named-01.walk", NAMES)
        self.write(self.repaired("numeric", "cisco/named-01.walk"), NUMBERS)
        code, err, shipped = self.bundle()
        self.assertEqual(code, 0, err)
        self.assertEqual(shipped, {"whole-01.walk": NUMBERS, "named-01.walk": NUMBERS})

    def test_a_walk_with_names_stops_it(self) -> None:
        self.write(self.corpus / "cisco/named-01.walk", NUMBERS + NAMES)
        code, err, shipped = self.bundle()
        self.assertNotEqual(code, 0)
        self.assertIn("named-01.walk names objects instead of numbers in 1 rows", err)
        self.assertEqual(shipped, {})

    def test_a_name_inside_a_value_is_fine(self) -> None:
        self.write(self.corpus / "cisco/oid-01.walk", ".1.3.6.1.2.1.1.2.0 = OID: A-MIB::b = c\n")
        self.assertEqual(self.bundle()[0], 0)

    def test_a_repair_of_nothing_stops_it(self) -> None:
        self.write(self.repaired("numeric", "cisco/gone-01.walk"), NUMBERS)
        code, err, _ = self.bundle()
        self.assertNotEqual(code, 0)
        self.assertIn("repairs no walk", err)

    def test_two_repairs_of_one_walk_stop_it(self) -> None:
        for kind in ("numeric", "ready"):
            self.write(self.repaired(kind, "cisco/whole-01.walk"), NUMBERS)
        code, err, _ = self.bundle()
        self.assertNotEqual(code, 0)
        self.assertIn("two repaired copies", err)


if __name__ == "__main__":
    unittest.main()
