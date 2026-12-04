"""Audit the original L3 terminal events and their named, scoped reruns."""
import hashlib
import json
import sys
from pathlib import Path


def read(path):
    return json.loads(path.read_bytes())


def checked(path, digest):
    if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
        raise ValueError(f"evidence digest mismatch at {path}")
    return path


def terminals(path):
    rows = {}
    for line in path.read_bytes().splitlines():
        event = json.loads(line)
        result = event["Action"]
        if result in {"skip", "build-fail"}:
            raise ValueError(f"{path}: {result} {event}")
        if result not in {"pass", "fail"}:
            continue
        key = event["Package"], event.get("Test", "")
        if key in rows:
            raise ValueError(f"{path}: repeated result {key}")
        rows[key] = result
    if not rows:
        raise ValueError(f"{path}: no tests executed")
    return rows


def verify_run(cache, edition, summary):
    original = cache / "architecture-evidence/ci" / summary["run"]
    repairs = cache / "neutrality/batch8"
    rows = {}
    patched = {}
    for name, digest in summary["sha256"].items():
        source = original / name
        if source.is_file():
            rows.update(terminals(checked(source, digest)))
        else:
            results = terminals(checked(repairs / name, digest))
            if set(results.values()) != {"pass"}:
                raise ValueError(f"unsuccessful retry {name}")
            patched.update(results)
    initial_failures = {key for key, value in rows.items() if value == "fail"}
    if initial_failures - patched.keys():
        raise ValueError(f"unresolved initial failures in {edition}")
    rows.update(patched)
    if set(rows.values()) != {"pass"}:
        raise ValueError(f"unresolved results in {edition}")
    packages = {package for package, name in rows if not name}
    if summary.get("inventory_sha256"):
        inventory = {
            entry["ImportPath"]
            for name, digest in summary["inventory_sha256"].items()
            for entry in read(checked(original / name, digest))
            if entry.get("TestGoFiles") or entry.get("XTestGoFiles")
        }
        if inventory != packages:
            raise ValueError(f"{edition}: package inventory differs from executed packages")
    names = [name for _, name in rows if name]
    counts = dict(packages=len(packages), tests=sum("/" not in n for n in names),
                  subtests=sum("/" in n for n in names))
    wire = "TestSQLiteCompleteAnonymousWire/" if edition == "sqlite" else "TestFullHTTPAnonymousWire/"
    if counts != summary["verified"] or sum(n.startswith(wire) for n in names) != 111:
        raise ValueError(f"{edition}: test or route count mismatch")
    engine = "sqlite" if edition == "sqlite" else "mongo"
    for case in ("A", "B", "C", "D", "D/capacity", "E", "F", "F/maintenance", "F/audit"):
        if f"TestCompleteReleaseScenarios/{engine}/{case}" not in names:
            raise ValueError(f"{edition}: absent scenario {case}")
    print(edition, counts, "unresolved=0 skipped=0")


def main():
    root = Path(__file__).resolve().parent
    cache = Path(sys.argv[1])
    gates = read(root / "batch-8-gates.json")
    for edition in ("mongo", "sqlite", "race"):
        verify_run(cache, edition, gates[edition])
    cold = gates["cold"]
    original = cache / "architecture-evidence/cold" / cold["run"] / "events.jsonl"
    rows = terminals(checked(original, cold["original_events_sha256"]))
    for name, digest in cold["retry_events_sha256"].items():
        results = terminals(checked(cache / "neutrality/batch8" / name / "events.jsonl", digest))
        if set(results.values()) != {"pass"}:
            raise ValueError(f"unsuccessful cold retry {name}")
        rows.update(results)
    branches = sorted(n for _, n in rows if n.count("/") == 1)
    if branches != cold["verified_branches"] or set(rows.values()) != {"pass"}:
        raise ValueError("unresolved physical removal or replacement")
    print("cold", len(branches), "branches passed")


if __name__ == "__main__":
    main()
