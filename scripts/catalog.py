import argparse
import fnmatch
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path, PurePosixPath

ROOT = Path(__file__).resolve().parents[1]
CATALOG = ROOT / "catalog.json"
MANIFEST = "boilerplate.json"
PLACEHOLDER = re.compile(r"\{([a-z][a-z0-9_]*)\}")
ENV_TEMPLATES = {".env.example", ".env.sample", ".env.template"}
LOCAL_FILES = {".DS_Store"}
WORKFLOWS = ".github/workflows"
ACTION_USE = re.compile(r"^\s*(?:-\s+)?uses:\s*([^@\s]+)@(\S+)", re.MULTILINE)
COMMIT = re.compile(r"[0-9a-f]{40}")

MANIFEST_KEYS = {
    "$schema": str,
    "id": str,
    "name": str,
    "summary": str,
    "language": str,
    "runtime": str,
    "kind": str,
    "maturity": str,
    "use_when": list,
    "avoid_when": list,
    "signals": list,
    "stack": dict,
    "docs": dict,
    "inputs": list,
    "options": list,
    "discovery": list,
    "scaffold": dict,
}
OPTIONAL_MANIFEST_KEYS = {"$schema"}
MATURITIES = {"experimental", "stable", "deprecated"}
SCAFFOLD_KEYS = {"exclude": list, "replace": list, "env_example": str, "after": list}
INPUT_KEYS = {"name", "prompt", "pattern", "example"}
OPTION_KEYS = {"name", "prompt", "multiple", "default", "choices"}
CHOICE_KEYS = {"value", "label", "hint", "paths", "lines", "env_prefixes"}
REQUIRED_CHOICE_KEYS = {"value", "label", "hint"}
DISCOVERY_KEYS = {"id", "ask", "why", "read"}
REQUIRED_DISCOVERY_KEYS = {"id", "ask", "why"}
TRIAGE_KEYS = {"id", "ask", "why"}


class CatalogError(Exception):
    pass


def read_json(path):
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError as error:
        raise CatalogError(f"{path.relative_to(ROOT)} does not exist") from error
    except json.JSONDecodeError as error:
        raise CatalogError(f"{path.relative_to(ROOT)} is not valid JSON: {error}") from error


def load_catalog():
    catalog = read_json(CATALOG)
    identifiers = catalog.get("boilerplates")

    if not isinstance(identifiers, list) or not identifiers:
        raise CatalogError("catalog.json must list at least one boilerplate")

    return catalog


def boilerplate_root(identifier):
    root = (ROOT / identifier).resolve()

    if ROOT not in root.parents:
        raise CatalogError(f"{identifier} is outside the catalog")

    return root


def load_manifest(identifier):
    return read_json(boilerplate_root(identifier) / MANIFEST)


def inside(root, relative):
    if not isinstance(relative, str) or not relative:
        return False

    path = PurePosixPath(relative)

    if path.is_absolute() or ".." in path.parts or "\\" in relative:
        return False

    base = root.resolve()
    target = (base / relative).resolve()

    return target == base or base in target.parents


def check_keys(problems, where, value, allowed, required):
    if not isinstance(value, dict):
        problems.append(f"{where} must be an object")

        return False

    unknown = sorted(set(value) - set(allowed))
    missing = sorted(set(required) - set(value))

    if unknown:
        problems.append(f"{where} has unknown keys: {', '.join(unknown)}")

    if missing:
        problems.append(f"{where} is missing keys: {', '.join(missing)}")

    return not missing


def check_manifest(identifier, manifest):
    problems = []
    root = boilerplate_root(identifier)
    required = set(MANIFEST_KEYS) - OPTIONAL_MANIFEST_KEYS

    if not check_keys(problems, "manifest", manifest, MANIFEST_KEYS, required):
        return problems

    for key, expected in MANIFEST_KEYS.items():
        if key in manifest and not isinstance(manifest[key], expected):
            problems.append(f"{key} must be of type {expected.__name__}")

    if problems:
        return problems

    if manifest["id"] != identifier:
        problems.append(f"id is {manifest['id']!r}, expected {identifier!r}")

    if manifest["maturity"] not in MATURITIES:
        problems.append(f"maturity must be one of {sorted(MATURITIES)}")

    if not manifest["use_when"]:
        problems.append("use_when must not be empty")

    problems += check_docs(root, manifest["docs"])
    names = check_inputs(problems, manifest["inputs"])
    names |= {option.get("name") for option in manifest["options"] if isinstance(option, dict)}
    check_options(problems, root, manifest["options"])
    check_discovery(problems, root, manifest["discovery"])
    check_scaffold(problems, root, manifest["scaffold"], names)

    return problems


def check_docs(root, docs):
    problems = []

    if not check_keys(problems, "docs", docs, {"guide", "agent_rules", "recipes"}, {"guide", "agent_rules"}):
        return problems

    for relative in [docs["guide"], docs["agent_rules"], *docs.get("recipes", [])]:
        if not inside(root, relative) or not (root / relative).is_file():
            problems.append(f"docs file {relative} does not exist")

    return problems


def check_inputs(problems, inputs):
    names = set()

    for position, entry in enumerate(inputs):
        where = f"inputs[{position}]"

        if not check_keys(problems, where, entry, INPUT_KEYS, INPUT_KEYS):
            continue

        names.add(entry["name"])

        try:
            pattern = re.compile(entry["pattern"])
        except re.error as error:
            problems.append(f"{where}.pattern does not compile: {error}")

            continue

        if not pattern.fullmatch(entry["example"]):
            problems.append(f"{where}.example does not match its own pattern")

    return names


def check_options(problems, root, options):
    for position, option in enumerate(options):
        where = f"options[{position}]"

        if not check_keys(problems, where, option, OPTION_KEYS, OPTION_KEYS):
            continue

        values = set()

        if not isinstance(option["choices"], list) or not isinstance(option["default"], list) or not option["default"]:
            problems.append(f"{where} needs a list of choices and a default with at least one value")

            continue

        for index, choice in enumerate(option["choices"]):
            if check_choice(problems, root, f"{where}.choices[{index}]", choice):
                values.add(choice["value"])

        unknown = sorted({str(value) for value in option["default"]} - values)

        if unknown:
            problems.append(f"{where}.default has values that are not choices: {', '.join(unknown)}")

        if not option["multiple"] and len(option["default"]) != 1:
            problems.append(f"{where}.default must have exactly one value")


def check_choice(problems, root, where, choice):
    if not check_keys(problems, where, choice, CHOICE_KEYS, REQUIRED_CHOICE_KEYS):
        return False

    if not isinstance(choice["value"], str) or not choice["value"]:
        problems.append(f"{where}.value must be a non-empty string")

        return False

    for relative in choice.get("paths", []):
        if not inside(root, relative) or not (root / relative).exists():
            problems.append(f"{where}.paths entry {relative} does not exist")

    for line in choice.get("lines", []):
        if not check_keys(problems, f"{where}.lines", line, {"file", "contains"}, {"file", "contains"}):
            continue

        target = root / line["file"]

        if not inside(root, line["file"]) or not target.is_file():
            problems.append(f"{where}.lines file {line['file']} does not exist")

            continue

        matches = [text for text in target.read_text(encoding="utf-8").splitlines() if line["contains"] in text]

        if len(matches) != 1:
            problems.append(f"{where}.lines expects one line with {line['contains']!r} in {line['file']}, found {len(matches)}")

    return True


def check_discovery(problems, root, discovery):
    for position, question in enumerate(discovery):
        where = f"discovery[{position}]"

        if not check_keys(problems, where, question, DISCOVERY_KEYS, REQUIRED_DISCOVERY_KEYS):
            continue

        relative = question.get("read")

        if relative and (not inside(root, relative) or not (root / relative).is_file()):
            problems.append(f"{where}.read file {relative} does not exist")


def check_scaffold(problems, root, scaffold, names):
    if not check_keys(problems, "scaffold", scaffold, SCAFFOLD_KEYS, SCAFFOLD_KEYS):
        return

    for position, rule in enumerate(scaffold["replace"]):
        where = f"scaffold.replace[{position}]"

        if not check_keys(problems, where, rule, {"from", "to", "files"}, {"from", "to"}):
            continue

        files = rule.get("files", [])

        if not isinstance(rule["from"], str) or not rule["from"] or not isinstance(rule["to"], str):
            problems.append(f"{where} needs a non-empty from and a to, both strings")

            continue

        if not isinstance(files, list) or not all(isinstance(pattern, str) and pattern for pattern in files):
            problems.append(f"{where}.files must be a list of path patterns")

            continue

        undefined = sorted(set(PLACEHOLDER.findall(rule["to"])) - names)

        if undefined:
            problems.append(f"{where}.to uses undefined inputs: {', '.join(undefined)}")

    for relative in scaffold["exclude"]:
        if not inside(root, relative):
            problems.append(f"scaffold.exclude entry {relative!r} must be a path inside the boilerplate")

    env_example = scaffold["env_example"]

    if env_example and (not inside(root, env_example) or not (root / env_example).is_file()):
        problems.append(f"scaffold.env_example {env_example} does not exist")

    for position, command in enumerate(scaffold["after"]):
        if not isinstance(command, list) or not command or not all(isinstance(part, str) for part in command):
            problems.append(f"scaffold.after[{position}] must be a non-empty list of strings")


def check_catalog(catalog):
    problems = []

    for position, question in enumerate(catalog.get("triage", [])):
        check_keys(problems, f"triage[{position}]", question, TRIAGE_KEYS | {"answers"}, TRIAGE_KEYS)

    return problems


def action_pins(directory):
    pins = {}

    for workflow in sorted((directory / WORKFLOWS).glob("*.y*ml")):
        for action, reference in ACTION_USE.findall(workflow.read_text(encoding="utf-8")):
            pins.setdefault(action, set()).add(reference)

    return pins


def check_actions(root, trusted):
    problems = []

    for action, references in sorted(action_pins(root).items()):
        unpinned = sorted(reference for reference in references if not COMMIT.fullmatch(reference))
        stale = sorted(references - trusted.get(action, references))

        if unpinned:
            problems.append(f"{action} must be pinned to a full commit, found {', '.join(unpinned)}")

        if stale:
            problems.append(f"{action} is pinned to {', '.join(stale)}, but {WORKFLOWS} at the catalog root uses another commit")

    return problems


def command_validate(_arguments):
    catalog = load_catalog()
    trusted = action_pins(ROOT)
    failures = {"catalog.json": [*check_catalog(catalog), *check_actions(ROOT, trusted)]}

    for identifier in catalog["boilerplates"]:
        try:
            manifest = check_manifest(identifier, load_manifest(identifier))
            failures[identifier] = [*manifest, *check_actions(boilerplate_root(identifier), trusted)]
        except CatalogError as error:
            failures[identifier] = [str(error)]

    for subject, problems in failures.items():
        for problem in problems:
            print(f"{subject}: {problem}", file=sys.stderr)

    if any(failures.values()):
        raise CatalogError("the catalog is not valid")

    print(f"{len(catalog['boilerplates'])} boilerplates are valid")


def command_list(arguments):
    catalog = load_catalog()
    manifests = [load_manifest(identifier) for identifier in catalog["boilerplates"]]

    if arguments.json:
        print(json.dumps({"triage": catalog.get("triage", []), "boilerplates": manifests}, indent=2))

        return

    for manifest in manifests:
        print(f"{manifest['id']}  [{manifest['language']}, {manifest['kind']}, {manifest['maturity']}]")
        print(f"  {manifest['summary']}")


def command_show(arguments):
    manifest = load_manifest(arguments.id)

    if arguments.json:
        print(json.dumps(manifest, indent=2))

        return

    print(f"{manifest['name']} ({manifest['id']})")
    print(manifest["summary"])

    for title, key in [("Use when", "use_when"), ("Avoid when", "avoid_when")]:
        print(f"\n{title}:")

        for line in manifest[key]:
            print(f"  - {line}")

    print("\nInputs:")

    for entry in manifest["inputs"]:
        print(f"  --set {entry['name']}=<{entry['prompt']}>  e.g. {entry['example']}")

    print("\nOptions:")

    for option in manifest["options"]:
        values = ", ".join(choice["value"] for choice in option["choices"])
        print(f"  --option {option['name']}=<{values}>  default {','.join(option['default'])}")

    print("\nAsk before writing domain code:")

    for question in manifest["discovery"]:
        print(f"  - {question['ask']}")


def parse_pairs(pairs, flag):
    parsed = {}

    for pair in pairs:
        name, separator, value = pair.partition("=")

        if not separator or not name or not value:
            raise CatalogError(f"{flag} expects name=value, got {pair!r}")

        parsed[name] = value

    return parsed


def resolve_inputs(manifest, given):
    known = {entry["name"]: entry for entry in manifest["inputs"]}
    unknown = sorted(set(given) - set(known))

    if unknown:
        raise CatalogError(f"unknown inputs: {', '.join(unknown)}")

    for name, entry in known.items():
        if name not in given:
            raise CatalogError(f"missing --set {name}=<{entry['prompt']}>, such as {entry['example']}")

        if not re.fullmatch(entry["pattern"], given[name]):
            raise CatalogError(f"{name}={given[name]!r} does not match {entry['pattern']}")

    return given


def resolve_options(manifest, given):
    known = {option["name"]: option for option in manifest["options"]}
    unknown = sorted(set(given) - set(known))

    if unknown:
        raise CatalogError(f"unknown options: {', '.join(unknown)}")

    selected = {}

    for name, option in known.items():
        values = given[name].split(",") if name in given else option["default"]
        allowed = {choice["value"] for choice in option["choices"]}
        invalid = sorted(set(values) - allowed)

        if invalid:
            raise CatalogError(f"{name} does not accept {', '.join(invalid)}; choose from {', '.join(sorted(allowed))}")

        if not option["multiple"] and len(values) != 1:
            raise CatalogError(f"{name} accepts exactly one value")

        selected[name] = list(dict.fromkeys(values))

    return selected


def unselected_choices(manifest, selected):
    return [
        choice
        for option in manifest["options"]
        for choice in option["choices"]
        if choice["value"] not in selected[option["name"]]
    ]


def source_files(root):
    listing = subprocess.run(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
        cwd=root,
        capture_output=True,
        check=False,
    )

    if listing.returncode == 0:
        listed = (name for name in listing.stdout.decode("utf-8").split("\0") if name)

        return sorted(name for name in listed if not is_ignored(name, []))

    patterns = ignore_patterns(root)
    found = (path.relative_to(root).as_posix() for path in root.rglob("*") if path.is_file())

    return sorted(name for name in found if not is_ignored(name, patterns))


def ignore_patterns(root):
    listing = root / ".gitignore"

    if not listing.is_file():
        return []

    rows = (row.strip() for row in listing.read_text(encoding="utf-8").splitlines())
    patterns = [row.rstrip("/") for row in rows if row and not row.startswith(("#", "!"))]
    unsupported = sorted(pattern for pattern in patterns if "**" in pattern.removeprefix("**/"))

    if unsupported:
        raise CatalogError(f"{listing} has patterns this script cannot apply without git: {', '.join(unsupported)}")

    return patterns


def is_ignored(relative, patterns):
    parts = PurePosixPath(relative).parts
    name = parts[-1]

    if ".git" in parts or name in LOCAL_FILES:
        return True

    if name not in ENV_TEMPLATES and (name == ".env" or name.startswith(".env.")):
        return True

    return any(matches_ignore(parts, pattern) for pattern in patterns)


def matches_ignore(parts, pattern):
    segments = PurePosixPath(pattern.removeprefix("**/").lstrip("/")).parts
    width = len(segments)
    anchored = pattern.startswith("/") or (width > 1 and not pattern.startswith("**/"))
    last = len(parts) - width
    starts = range(min(last, 0) + 1) if anchored else range(last + 1)

    return any(matches_path(parts[start : start + width], segments) for start in starts)


def matches_path(parts, segments):
    return len(parts) == len(segments) and all(
        fnmatch.fnmatchcase(part, segment) for part, segment in zip(parts, segments)
    )


def is_under(relative, prefixes):
    parts = PurePosixPath(relative).parts

    return any(parts[: len(PurePosixPath(prefix).parts)] == PurePosixPath(prefix).parts for prefix in prefixes)


def copy_tree(root, staging, dropped):
    copied = []

    for relative in source_files(root):
        source = root / relative

        if is_under(relative, dropped) or source.is_symlink() or not source.is_file():
            continue

        target = staging / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, target)
        copied.append(relative)

    return copied


def edit_text(path, transform):
    try:
        with path.open(encoding="utf-8", newline="") as source:
            original = source.read()
    except UnicodeDecodeError:
        return

    updated = transform(original)

    if updated == original:
        return

    with path.open("w", encoding="utf-8", newline="") as target:
        target.write(updated)


def drop_lines(staging, choices):
    for choice in choices:
        for line in choice.get("lines", []):
            target = staging / line["file"]

            if not inside(staging, line["file"]) or not target.is_file():
                continue

            marker = line["contains"]
            edit_text(target, lambda text, marker=marker: "".join(
                row for row in text.splitlines(keepends=True) if marker not in row
            ))


def drop_variables(staging, env_example, choices):
    prefixes = tuple(prefix for choice in choices for prefix in choice.get("env_prefixes", []))
    target = staging / env_example

    if not env_example or not prefixes or not inside(staging, env_example) or not target.is_file():
        return

    def transform(text):
        kept = [row for row in text.splitlines() if not row.startswith(prefixes)]
        compact = [row for position, row in enumerate(kept) if row or (position > 0 and kept[position - 1])]

        return "\n".join(compact).rstrip("\n") + "\n"

    edit_text(target, transform)


def apply_replacements(staging, copied, rules, inputs):
    for relative in copied:
        target = staging / relative

        if not target.is_file():
            continue

        parts = PurePosixPath(relative).parts
        targets = {
            rule["from"]: PLACEHOLDER.sub(lambda match: inputs[match.group(1)], rule["to"])
            for rule in rules
            if "files" not in rule
            or any(matches_path(parts, PurePosixPath(pattern).parts) for pattern in rule["files"])
        }

        if not targets:
            continue

        matcher = re.compile("|".join(re.escape(source) for source in sorted(targets, key=len, reverse=True)))

        edit_text(target, lambda text, matcher=matcher, targets=targets: matcher.sub(
            lambda match: targets[match.group(0)], text
        ))


def run_after(destination, commands):
    environment = {**os.environ, "GOWORK": "off"}

    for command in commands:
        print(f"$ {' '.join(command)}")

        try:
            subprocess.run(command, cwd=destination, check=True, env=environment)
        except (OSError, subprocess.CalledProcessError) as error:
            raise CatalogError(f"the project was created at {destination}, but {' '.join(command)!r} failed: {error}") from error


def command_new(arguments):
    manifest = load_manifest(arguments.id)
    problems = check_manifest(arguments.id, manifest)

    if problems:
        raise CatalogError(f"{arguments.id} has an invalid manifest: {'; '.join(problems)}")

    root = boilerplate_root(arguments.id)
    destination = Path(arguments.destination).absolute()
    inputs = resolve_inputs(manifest, parse_pairs(arguments.set, "--set"))
    selected = resolve_options(manifest, parse_pairs(arguments.option, "--option"))
    removed = unselected_choices(manifest, selected)
    scaffold = manifest["scaffold"]

    if destination.exists() or destination.is_symlink():
        raise CatalogError(f"{destination} already exists")

    if not destination.parent.is_dir():
        raise CatalogError(f"{destination.parent} is not a directory")

    dropped = [*scaffold["exclude"], *(path for choice in removed for path in choice.get("paths", []))]

    with tempfile.TemporaryDirectory(dir=destination.parent, prefix=".scaffold-") as workspace:
        staging = Path(workspace) / "project"
        staging.mkdir()

        copied = copy_tree(root, staging, dropped)
        drop_lines(staging, removed)
        drop_variables(staging, scaffold["env_example"], removed)
        values = {**inputs, **{name: chosen[0] for name, chosen in selected.items()}}
        apply_replacements(staging, copied, scaffold["replace"], values)
        staging.rename(destination)

    print(f"created {destination} from {manifest['id']} with {len(copied)} files")

    for name, values in selected.items():
        print(f"  {name}: {', '.join(values)}")

    if not arguments.skip_after:
        run_after(destination, scaffold["after"])

    print(f"next: read {manifest['docs']['guide']} and {manifest['docs']['agent_rules']} in the new project")


def build_parser():
    parser = argparse.ArgumentParser(description="Inspect the boilerplate catalog and create projects from it.")
    commands = parser.add_subparsers(dest="command", required=True)

    listing = commands.add_parser("list", help="list the boilerplates")
    listing.add_argument("--json", action="store_true", help="print every manifest and the triage questions as JSON")
    listing.set_defaults(run=command_list)

    show = commands.add_parser("show", help="describe one boilerplate")
    show.add_argument("id")
    show.add_argument("--json", action="store_true")
    show.set_defaults(run=command_show)

    validate = commands.add_parser("validate", help="check catalog.json and every manifest")
    validate.set_defaults(run=command_validate)

    new = commands.add_parser("new", help="create a project from a boilerplate")
    new.add_argument("id")
    new.add_argument("destination")
    new.add_argument("--set", action="append", default=[], metavar="NAME=VALUE")
    new.add_argument("--option", action="append", default=[], metavar="NAME=VALUE[,VALUE]")
    new.add_argument("--skip-after", action="store_true", help="do not run the commands listed in scaffold.after")
    new.set_defaults(run=command_new)

    return parser


def main():
    arguments = build_parser().parse_args()

    try:
        arguments.run(arguments)
    except CatalogError as error:
        print(f"error: {error}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
