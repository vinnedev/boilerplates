import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path, PurePosixPath

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "catalog.py"
AFTER = [] if os.environ.get("CATALOG_RUN_AFTER") else ["--skip-after"]



def load_script():
    specification = importlib.util.spec_from_file_location("catalog", SCRIPT)
    module = importlib.util.module_from_spec(specification)
    specification.loader.exec_module(module)

    return module


catalog = load_script()


def run(*arguments):
    return subprocess.run([sys.executable, str(SCRIPT), *arguments], capture_output=True, text=True, check=False)


def manifests():
    index = json.loads((ROOT / "catalog.json").read_text(encoding="utf-8"))

    return [json.loads((ROOT / identifier / "boilerplate.json").read_text(encoding="utf-8")) for identifier in index["boilerplates"]]


def example_inputs(manifest):
    return [flag for entry in manifest["inputs"] for flag in ("--set", f"{entry['name']}={entry['example']}")]


def selections(manifest):
    yield []

    for option in manifest["options"]:
        for choice in option["choices"]:
            yield ["--option", f"{option['name']}={choice['value']}"]

        if option["multiple"]:
            everything = ",".join(choice["value"] for choice in option["choices"])

            yield ["--option", f"{option['name']}={everything}"]


def text_files(project):
    for path in project.rglob("*"):
        if not path.is_file():
            continue

        try:
            yield path, path.read_text(encoding="utf-8")
        except UnicodeDecodeError:
            continue


class CatalogTest(unittest.TestCase):
    def test_validate(self):
        result = run("validate")

        self.assertEqual(result.returncode, 0, result.stderr)

    def test_list_json_carries_triage_and_manifests(self):
        result = run("list", "--json")

        self.assertEqual(result.returncode, 0, result.stderr)

        listing = json.loads(result.stdout)

        self.assertTrue(listing["triage"])
        self.assertEqual([entry["id"] for entry in listing["boilerplates"]], [manifest["id"] for manifest in manifests()])

    def test_new_prunes_unselected_choices(self):
        for manifest in manifests():
            for selection in selections(manifest):
                with self.subTest(boilerplate=manifest["id"], selection=selection), tempfile.TemporaryDirectory() as workspace:
                    project = Path(workspace) / "project"
                    result = run("new", manifest["id"], str(project), *example_inputs(manifest), *selection, *AFTER)

                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assert_pruned(manifest, selection, project)

    def assert_pruned(self, manifest, selection, project):
        chosen = {}

        for flag in selection[1::2]:
            name, _, values = flag.partition("=")
            chosen[name] = values.split(",")

        self.assertFalse((project / "boilerplate.json").exists())

        for option in manifest["options"]:
            selected = chosen.get(option["name"], option["default"])

            for choice in option["choices"]:
                kept = choice["value"] in selected

                for relative in choice.get("paths", []):
                    self.assertEqual((project / relative).exists(), kept, f"{relative} with {selected}")

                for line in choice.get("lines", []):
                    present = line["contains"] in (project / line["file"]).read_text(encoding="utf-8")

                    self.assertEqual(present, kept, f"{line['contains']} in {line['file']} with {selected}")

                env_example = manifest["scaffold"]["env_example"]

                for prefix in choice.get("env_prefixes", []) if env_example else []:
                    rows = (project / env_example).read_text(encoding="utf-8").splitlines()

                    self.assertEqual(any(row.startswith(prefix) for row in rows), kept, f"{prefix} with {selected}")

        for rule in manifest["scaffold"]["replace"]:
            if "files" in rule:
                continue

            for path, text in text_files(project):
                self.assertNotIn(rule["from"], text, f"{rule['from']} left in {path.relative_to(project)}")

    def test_new_keeps_a_module_path_that_contains_the_template_name(self):
        for manifest in manifests():
            names = {entry["name"] for entry in manifest["inputs"]}
            template = manifest["id"].rsplit("/", 1)[-1]

            if not {"module", "service"} <= names:
                continue

            module = f"github.com/acme/{template}"

            with self.subTest(boilerplate=manifest["id"]), tempfile.TemporaryDirectory() as workspace:
                project = Path(workspace) / "project"
                result = run("new", manifest["id"], str(project), "--set", f"module={module}", "--set", "service=billing", "--skip-after")

                self.assertEqual(result.returncode, 0, result.stderr)

                for path, text in text_files(project):
                    if path.suffix != ".go" and path.name != "go.mod":
                        continue

                    self.assertNotIn("github.com/acme/billing", text, f"module path rewritten in {path.relative_to(project)}")

                self.assertIn(f"module {module}\n", (project / "go.mod").read_text(encoding="utf-8"))

    def test_new_never_copies_local_environment_files(self):
        manifest = manifests()[0]
        secret = ROOT / manifest["id"] / ".env"

        if secret.exists():
            self.skipTest(f"{secret} already exists")

        secret.write_text("TOKEN=local-only\n", encoding="utf-8")
        self.addCleanup(secret.unlink)

        with tempfile.TemporaryDirectory() as workspace:
            project = Path(workspace) / "project"
            result = run("new", manifest["id"], str(project), *example_inputs(manifest), "--skip-after")

            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertFalse((project / ".env").exists())
            self.assertTrue((project / manifest["scaffold"]["env_example"]).exists())

    def test_manifest_paths_must_stay_inside_the_boilerplate(self):
        root = ROOT / manifests()[0]["id"]

        for relative in ["../outside", "/etc/hosts", "cmd/../../outside", "", "cmd\\..\\outside"]:
            with self.subTest(relative=relative):
                self.assertFalse(catalog.inside(root, relative))

        self.assertTrue(catalog.inside(root, "cmd"))

    def test_replace_rules_are_type_checked(self):
        root = ROOT / manifests()[0]["id"]
        scaffold = {"exclude": ["../outside"], "env_example": "", "after": [], "replace": [
            {"from": "", "to": "x"},
            {"from": "a", "to": "b", "files": "cmd/*.go"},
        ]}
        problems = []

        catalog.check_scaffold(problems, root, scaffold, set())

        self.assertEqual(len(problems), 3, problems)

    def test_ignore_patterns_without_git(self):
        cases = [
            ("bin/app", "/bin", True),
            ("cmd/bin/app", "/bin", False),
            ("a/b/credentials.json", "**/credentials.json", True),
            ("credentials.json", "**/credentials.json", True),
            ("x/node_modules/y.js", "node_modules", True),
            ("a/docs/build/x", "docs/build", False),
            ("a/key.pem", "*.pem", True),
        ]

        for relative, pattern, want in cases:
            with self.subTest(relative=relative, pattern=pattern):
                self.assertEqual(catalog.matches_ignore(PurePosixPath(relative).parts, pattern), want)

        for name in [".env", ".env.local", "config/.env.production"]:
            self.assertTrue(catalog.is_ignored(name, []), name)

        self.assertFalse(catalog.is_ignored(".env.example", []))

    def test_new_rejects_invalid_requests(self):
        manifest = manifests()[0]
        valid = example_inputs(manifest)
        first = manifest["inputs"][0]

        cases = {
            "missing_inputs": [],
            "malformed_input": ["--set", f"{first['name']}=not valid!"] + valid[2:],
            "unknown_input": [*valid, "--set", "nonsense=1"],
            "unknown_option": [*valid, "--option", "nonsense=1"],
        }

        for name, arguments in cases.items():
            with self.subTest(name), tempfile.TemporaryDirectory() as workspace:
                project = Path(workspace) / "project"
                result = run("new", manifest["id"], str(project), *arguments, "--skip-after")

                self.assertNotEqual(result.returncode, 0)
                self.assertFalse(project.exists())

    def test_new_refuses_existing_destination(self):
        manifest = manifests()[0]

        with tempfile.TemporaryDirectory() as workspace:
            result = run("new", manifest["id"], workspace, *example_inputs(manifest), "--skip-after")

            self.assertNotEqual(result.returncode, 0)
            self.assertIn("already exists", result.stderr)

    def test_unknown_boilerplate(self):
        result = run("show", "../outside")

        self.assertNotEqual(result.returncode, 0)


if __name__ == "__main__":
    unittest.main()
