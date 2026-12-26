#!/usr/bin/env python3
import importlib.util
import pathlib
import unittest

spec = importlib.util.spec_from_file_location("pins", pathlib.Path(__file__).with_name("check-library-pins.py"))
pins = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pins)

CLL = "github.com/action-state-group/checkpointed-local-log/go"
STORE = "go get github.com/action-state-group/capsule-evidence/go/store@v0.2.0\n"


def files(**over):
    base = {
        "deal/go/go.mod": "require (\n\tgithub.com/action-state-group/capsule-evidence/go v0.2.0\n\t%s v0.10.0 // indirect\n)\n" % CLL,
        "engine/go/go.mod": "require %s v0.9.0\n" % CLL,
        "rust/Cargo.lock": '[[package]]\nname = "checkpointed-local-log"\nversion = "0.3.0"\n',
        "README.md": STORE,
        "docs/GUIDE.md": STORE,
    }
    base.update(over)
    return base


LAG = {("engine/go/go.mod", "checkpointed-local-log", "0.9.0"): "reason"}


class Check(unittest.TestCase):
    def test_a_listed_lag_passes(self):
        self.assertEqual(pins.check(files(), LAG), [])

    def test_an_unlisted_second_version_fails(self):
        self.assertEqual(pins.check(files(), {}), ["engine/go/go.mod: checkpointed-local-log 0.9.0, the repository is on 0.10.0"])

    def test_an_exception_nothing_needs_fails(self):
        level = files(**{"engine/go/go.mod": "require %s v0.10.0\n" % CLL})
        self.assertEqual(pins.check(level, LAG), ["exception no longer needed: engine/go/go.mod checkpointed-local-log 0.9.0; remove it"])

    def test_two_versions_in_one_lock_fail(self):
        lock = files()["rust/Cargo.lock"] + '\n[[package]]\nname = "checkpointed-local-log"\nversion = "0.4.0"\n'
        self.assertEqual(
            pins.check(files(**{"rust/Cargo.lock": lock}), LAG),
            ["rust/Cargo.lock: checkpointed-local-log 0.3.0, the repository is on 0.4.0"],
        )

    def test_a_stale_or_missing_document_pin_fails(self):
        got = pins.check(files(**{"README.md": STORE.replace("v0.2.0", "v0.1.0"), "docs/GUIDE.md": ""}), LAG)
        self.assertEqual(
            got,
            [
                "README.md: go get capsule-evidence/go/store@v0.1.0, deal/go/go.mod requires v0.2.0",
                "docs/GUIDE.md: no capsule-evidence/go/store pin found",
            ],
        )

    def test_only_what_is_required_is_read(self):
        self.assertEqual(list(pins.go_pins('module x\nrequire "%s" v0.1.0\n' % CLL)), [("checkpointed-local-log", "0.1.0")])
        text = "module x\nrequire (\n  %s v0.1.0\n)\nexclude (\n\t%s v0.2.0\n)\nreplace %s v0.3.0 => ../x\n" % (CLL, CLL, CLL)
        self.assertEqual(list(pins.go_pins(text)), [("checkpointed-local-log", "0.1.0")])

    def test_pre_releases_compare_by_number(self):
        self.assertGreater(pins.version_key("1.0.0-rc.10"), pins.version_key("1.0.0-rc.2"))

    def test_a_document_without_the_command_fails(self):
        for text in (STORE.replace("go get", "go list -m"), "# " + STORE):
            got = pins.check(files(**{"README.md": text}), LAG)
            self.assertEqual(got, ["README.md: no capsule-evidence/go/store pin found"])

    def test_a_release_is_newer_than_its_pseudo_version(self):
        self.assertGreater(pins.version_key("0.11.0"), pins.version_key("0.11.0-20260101000000-abcdefabcdef"))
        self.assertGreater(pins.version_key("0.11.1-0.20260101000000-abcdefabcdef"), pins.version_key("0.11.0"))


if __name__ == "__main__":
    unittest.main()
