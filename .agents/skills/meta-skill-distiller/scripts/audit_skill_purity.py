#!/usr/bin/env python3
"""Zero-dependency portability, tone, link, and schema linter for Agent Skills.

Audits all `<skills_root>/*/SKILL.md` (and their local `references/*.md`) to enforce:
1. Valid YAML frontmatter (`name` matches directory name, 3rd-person `Use ...` description).
2. Strict zero repo-path leakage inside portable skills (excluding `--project-prefix`).
3. Calm causal prose free of authoritarian slogans outside quoted meta-examples.
4. Valid relative Markdown links (`references/...`, `scripts/...`).
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any


REPO_LEAK_PATTERNS: list[tuple[str, re.Pattern[str]]] = [
    ("repo-backend-path", re.compile(r"\bbackend/[A-Za-z0-9_.\-/*]+")),
    ("repo-frontend-path", re.compile(r"\bfrontend/[A-Za-z0-9_.\-/*]+")),
    ("repo-console-path", re.compile(r"\bconsole/[A-Za-z0-9_.\-/*]+")),
    ("repo-packages-path", re.compile(r"\bpackages/(?:design-system|app-shell|host-ports|contracts-sdk|domains)\b")),
    ("repo-apps-web-path", re.compile(r"\bapps/web/src/")),
]

AUTHORITARIAN_WORDS = ("严禁", "铁律", "硬红线", "绝不允许")

QUOTED_SPAN_RE = re.compile(r"“[^”]*”|\"[^\"]*\"|`[^`]*`")
LINK_RE = re.compile(r"\[[^\]]+\]\(([^)#\s]+)(?:#[^)]*)?\)")


def parse_frontmatter(text: str) -> tuple[dict[str, str], str, list[str]]:
    errors: list[str] = []
    if not text.startswith("---\n") and not text.startswith("---\r\n"):
        return {}, text, ["missing YAML frontmatter opening '---'"]
    lines = text.splitlines()
    end_idx = -1
    for idx in range(1, len(lines)):
        if lines[idx].strip() == "---":
            end_idx = idx
            break
    if end_idx == -1:
        return {}, text, ["unclosed YAML frontmatter"]

    fm_lines = lines[1:end_idx]
    body = "\n".join(lines[end_idx + 1 :])
    data: dict[str, str] = {}
    current_key: str | None = None
    buf: list[str] = []

    for raw in fm_lines:
        if raw.startswith((" ", "\t")) and current_key is not None:
            buf.append(raw.strip())
            continue
        if current_key is not None:
            data[current_key] = " ".join(x for x in buf if x).strip()
            current_key = None
            buf = []
        m = re.match(r"^([A-Za-z0-9_-]+):\s*(.*)$", raw)
        if not m:
            continue
        key, val = m.group(1), m.group(2).strip()
        if val in (">-", ">", "|", "|-"):
            current_key = key
            buf = []
        else:
            data[key] = val.strip("\"'")

    if current_key is not None:
        data[current_key] = " ".join(x for x in buf if x).strip()

    return data, body, errors


def strip_quoted_meta_examples(line: str) -> str:
    """Remove quoted spans so meta-docs explaining what phrases to avoid do not false-positive."""
    return QUOTED_SPAN_RE.sub("", line)


def audit_skill_dir(skill_dir: Path, project_prefix: str | None) -> dict[str, Any]:
    skill_name = skill_dir.name
    skill_md = skill_dir / "SKILL.md"
    is_project_scoped = bool(project_prefix and skill_name.startswith(f"{project_prefix}-"))
    violations: list[dict[str, Any]] = []

    if not skill_md.is_file():
        return {
            "skill": skill_name,
            "portable": not is_project_scoped,
            "lines": 0,
            "violations": [{"rule": "missing-skill-md", "file": str(skill_md), "detail": "SKILL.md not found"}],
        }

    text = skill_md.read_text(encoding="utf-8")
    fm, body, fm_errors = parse_frontmatter(text)
    for err in fm_errors:
        violations.append({"rule": "frontmatter", "file": skill_md.name, "detail": err})

    if fm.get("name") != skill_name:
        violations.append(
            {
                "rule": "frontmatter-name-mismatch",
                "file": skill_md.name,
                "detail": f"frontmatter name '{fm.get('name')}' != directory '{skill_name}'",
            }
        )

    desc = fm.get("description", "")
    if not desc:
        violations.append({"rule": "frontmatter-description-missing", "file": skill_md.name, "detail": "empty description"})
    elif not re.match(r"^(Use\b|Use ONLY\b)", desc):
        violations.append(
            {
                "rule": "frontmatter-description-trigger-style",
                "file": skill_md.name,
                "detail": f"description should start with third-person trigger ('Use ...' / 'Use ONLY ...'), got: {desc[:48]!r}",
            }
        )

    files_to_scan = [skill_md]
    refs_dir = skill_dir / "references"
    if refs_dir.is_dir():
        files_to_scan.extend(sorted(refs_dir.glob("*.md")))

    for md_file in files_to_scan:
        rel_name = str(md_file.relative_to(skill_dir)).replace("\\", "/")
        md_text = md_file.read_text(encoding="utf-8")

        # Line-by-line fence-aware link, portability, and tone check
        fence_len = 0
        for lineno, raw_line in enumerate(md_text.splitlines(), start=1):
            stripped = raw_line.strip()
            fence_match = re.match(r"^(`{3,})", stripped)
            if fence_match:
                ticks = len(fence_match.group(1))
                if fence_len == 0:
                    fence_len = ticks
                elif ticks >= fence_len and stripped == "`" * ticks:
                    fence_len = 0
                continue
            if fence_len > 0:
                continue

            for m in LINK_RE.finditer(raw_line):
                target = m.group(1)
                if target.startswith(("http://", "https://", "mailto:", "file://", "conversation://")):
                    continue
                resolved = (md_file.parent / target).resolve()
                if not resolved.exists():
                    violations.append(
                        {
                            "rule": "broken-relative-link",
                            "file": f"{rel_name}:{lineno}",
                            "detail": f"relative link target '{target}' does not exist",
                        }
                    )

            if not is_project_scoped:
                for pat_name, pat in REPO_LEAK_PATTERNS:
                    m = pat.search(raw_line)
                    if m:
                        violations.append(
                            {
                                "rule": f"portability-leak:{pat_name}",
                                "file": f"{rel_name}:{lineno}",
                                "detail": f"portable skill contains repo-specific path '{m.group(0)}'",
                            }
                        )
                if project_prefix and re.search(rf"\b{re.escape(project_prefix)}\b", raw_line, re.IGNORECASE):
                    violations.append(
                        {
                            "rule": "portability-leak:project-name",
                            "file": f"{rel_name}:{lineno}",
                            "detail": f"portable skill mentions project identifier '{project_prefix}'",
                        }
                    )

            unquoted = strip_quoted_meta_examples(raw_line)
            for word in AUTHORITARIAN_WORDS:
                if word in unquoted:
                    violations.append(
                        {
                            "rule": "authoritarian-tone",
                            "file": f"{rel_name}:{lineno}",
                            "detail": f"found authoritarian phrase '{word}'; prefer calm causal explanation",
                        }
                    )

    return {
        "skill": skill_name,
        "portable": not is_project_scoped,
        "lines": len(text.splitlines()),
        "violations": violations,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Audit Agent Skills for frontmatter, portability purity, tone, and links.")
    parser.add_argument("skills_root", type=Path, help="Path to the skills directory (e.g. .agents/skills)")
    parser.add_argument(
        "--project-prefix",
        default=None,
        help="Optional prefix for repository-specific workflow skills allowed to cite local repo paths (e.g. 'myrepo')",
    )
    parser.add_argument("--skill", action="append", default=[], help="Limit audit to specific skill folder name(s)")
    parser.add_argument("--json", action="store_true", dest="as_json", help="Emit structured JSON report")
    args = parser.parse_args(argv)

    root: Path = args.skills_root.resolve()
    if not root.is_dir():
        print(f"error: skills root not found: {root}", file=sys.stderr)
        return 2

    skill_dirs = sorted(p for p in root.iterdir() if p.is_dir() and not p.name.startswith("."))
    if args.skill:
        wanted = set(args.skill)
        skill_dirs = [p for p in skill_dirs if p.name in wanted]

    results = [audit_skill_dir(d, args.project_prefix) for d in skill_dirs]
    total_violations = sum(len(r["violations"]) for r in results)

    report = {
        "skills_root": str(root),
        "project_prefix": args.project_prefix,
        "audited_count": len(results),
        "portable_count": sum(1 for r in results if r["portable"]),
        "total_violations": total_violations,
        "results": results,
    }

    if args.as_json:
        print(json.dumps(report, ensure_ascii=False, indent=2))
    else:
        print(
            f"Audited {report['audited_count']} skills "
            f"({report['portable_count']} portable, {report['audited_count'] - report['portable_count']} project-scoped): "
            f"{total_violations} violation(s)."
        )
        for r in results:
            if not r["violations"]:
                continue
            print(f"\n[{r['skill']}] ({len(r['violations'])} violation(s)):")
            for v in r["violations"]:
                print(f"  - {v['file']} [{v['rule']}]: {v['detail']}")

    return 0 if total_violations == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
