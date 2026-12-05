import json
import os
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.dirname(HERE))

from manifestml import commands  # noqa: E402


class FakeRepo:
    def __init__(self, case):
        self.set = set(case.get("files", []))
        self._scripts, self._main = case.get("scripts", {}), case.get("main", {})

    def scripts(self, folder):
        return self._scripts.get(folder, {})

    def package(self, folder):
        return {"main": self._main[folder]} if folder in self._main else {}


class Shared(unittest.TestCase):
    """The cases cmd/cubby-eval's Go implementation is tested with too."""

    def test_cases(self):
        with open(os.path.join(os.path.dirname(HERE), "testdata", "commands.json")) as f:
            cases = json.load(f)
        for case in cases:
            with self.subTest(case["line"]):
                c = commands.canonical(case["line"], ".", FakeRepo(case), case.get("strict", True))
                self.assertEqual(commands_key(c), case["want"])
                if "port" in case:
                    self.assertEqual(c["port"], case["port"])


def commands_key(c):
    return None if c is None else "%s %s %s" % (c["launcher"], c["entry"], c["mode"])


if __name__ == "__main__":
    unittest.main()
