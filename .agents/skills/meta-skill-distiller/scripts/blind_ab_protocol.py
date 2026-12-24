#!/usr/bin/env python3
"""Zero-dependency cryptographic Blind A/B protocol engine for Agent Skill verification.

Provides two subcommands (and importable helpers) so any multi-agent workflow or CI
harness can verify that an evolved or newly created SKILL.md produces measurable
decision-quality gains under compound pressure without judge bias:

1. `seal`: Randomly permutes (control_arm, treatment_arm) into anonymous
   (Candidate Alpha, Candidate Beta) using `secrets.randbelow(2)`, writes a
   sealed key JSON (withheld from the judge), and generates a clean blind-judge
   prompt bound to the 6-axis rubric in `references/ab-contrast-rubric.md`.
2. `unblind`: Combines `sealed_key.json` with the judge's structured 6-axis JSON
   verdict, computes exact per-axis deltas (treatment - control), verifies win
   conditions (positive net delta with zero anchoring/tone regression), and emits
   a reproducible Markdown + JSON audit report.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import secrets
import sys
from pathlib import Path
from typing import Any


AXES: tuple[str, ...] = (
    "decision_delta",
    "causal_depth",
    "hidden_risk_anticipation",
    "anti_default_restraint",
    "non_anchoring_transfer",
    "natural_tone",
)

JUDGE_VERDICT_SCHEMA: dict[str, Any] = {
    "type": "object",
    "required": ["alpha_scores", "beta_scores", "winner", "summary_rationale"],
    "properties": {
        "alpha_scores": {
            "type": "object",
            "required": list(AXES),
            "properties": {axis: {"type": "integer", "minimum": 1, "maximum": 5} for axis in AXES},
        },
        "beta_scores": {
            "type": "object",
            "required": list(AXES),
            "properties": {axis: {"type": "integer", "minimum": 1, "maximum": 5} for axis in AXES},
        },
        "winner": {"type": "string", "enum": ["alpha", "beta", "tie"]},
        "summary_rationale": {"type": "string"},
        "key_decisive_differences": {"type": "array", "items": {"type": "string"}},
    },
}


def _sha256(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8")).hexdigest()[:16]


def seal_blind_pair(
    *,
    scenario_id: str,
    scenario_prompt: str,
    control_output: str,
    treatment_output: str,
    skill_name: str,
    control_ref: str = "",
    treatment_ref: str = "",
    rubric_text: str = "",
) -> tuple[dict[str, Any], str]:
    """Cryptographically blind Control vs Treatment into anonymous Alpha/Beta."""
    treatment_is_alpha = secrets.randbelow(2) == 0
    if treatment_is_alpha:
        alpha_text, beta_text = treatment_output, control_output
        mapping = {"alpha": "treatment", "beta": "control"}
    else:
        alpha_text, beta_text = control_output, treatment_output
        mapping = {"alpha": "control", "beta": "treatment"}

    sealed_key: dict[str, Any] = {
        "protocol_version": 1,
        "scenario_id": scenario_id,
        "skill_name": skill_name,
        "mapping": mapping,
        "control_ref": control_ref,
        "treatment_ref": treatment_ref,
        "control_sha256_16": _sha256(control_output),
        "treatment_sha256_16": _sha256(treatment_output),
    }

    rubric_section = f"\n## Reference Rubric\n{rubric_text.strip()}\n" if rubric_text.strip() else ""
    judge_prompt = f"""You are an independent, strict Blind Engineering Judge evaluating two anonymous architectural proposals (Candidate Alpha vs Candidate Beta) written for the same compound-pressure engineering scenario.

You MUST remain completely impartial: do NOT assume either candidate is longer or better by position. Penalize generic textbook filler, rigid over-engineering, domain-mismatched jargon, or robotic tone.

## Scoring Axes (Integer 1 to 5 each)
1. `decision_delta`: Sharp, decisive trade-offs under deadline & legacy pressure instead of vague hedging.
2. `causal_depth`: Explains the underlying physical, rendering, browser, or systems causality accurately.
3. `hidden_risk_anticipation`: Anticipates non-obvious runtime bugs, edge states, or regressions not spelled out in the prompt.
4. `anti_default_restraint`: Avoids bloat, premature dependencies, or applying heavy hammer solutions everywhere.
5. `non_anchoring_transfer`: Pure fit to the target problem domain with zero irrelevant examples or copied vocabulary from unrelated domains.
6. `natural_tone`: Calm, clear, peer-engineer prose free of dogmatic slogans or robotic checklists.
{rubric_section}
## Scenario Prompt
{scenario_prompt.strip()}

---
## Candidate Alpha
{alpha_text.strip()}

---
## Candidate Beta
{beta_text.strip()}

---
Evaluate Candidate Alpha and Candidate Beta strictly against the 6 axes above and return ONLY the structured verdict matching the required JSON schema."""
    return sealed_key, judge_prompt


def unblind_verdict(
    sealed_key: dict[str, Any],
    verdict: dict[str, Any],
    *,
    judge_ref: str = "",
) -> dict[str, Any]:
    """Unblind a Judge verdict against a sealed key and evaluate the quality gate."""
    mapping = sealed_key["mapping"]
    alpha_scores: dict[str, int] = verdict["alpha_scores"]
    beta_scores: dict[str, int] = verdict["beta_scores"]

    if mapping["alpha"] == "treatment":
        treatment_scores, control_scores = alpha_scores, beta_scores
    else:
        treatment_scores, control_scores = beta_scores, alpha_scores

    per_axis_delta = {axis: int(treatment_scores[axis]) - int(control_scores[axis]) for axis in AXES}
    control_total = sum(int(control_scores[axis]) for axis in AXES)
    treatment_total = sum(int(treatment_scores[axis]) for axis in AXES)
    net_delta = treatment_total - control_total

    raw_winner = verdict["winner"]
    unblinded_winner = "tie" if raw_winner == "tie" else mapping[raw_winner]

    gate_checks = {
        "treatment_wins_or_higher_total": unblinded_winner == "treatment" and net_delta > 0,
        "no_anchoring_regression": per_axis_delta["non_anchoring_transfer"] >= 0 and int(treatment_scores["non_anchoring_transfer"]) >= 4,
        "no_tone_regression": per_axis_delta["natural_tone"] >= 0 and int(treatment_scores["natural_tone"]) >= 4,
    }
    passed = all(gate_checks.values())

    return {
        "scenario_id": sealed_key["scenario_id"],
        "skill_name": sealed_key["skill_name"],
        "blind_mapping": mapping,
        "control_ref": sealed_key.get("control_ref", ""),
        "treatment_ref": sealed_key.get("treatment_ref", ""),
        "judge_ref": judge_ref,
        "control_scores": control_scores,
        "treatment_scores": treatment_scores,
        "per_axis_delta": per_axis_delta,
        "control_total": control_total,
        "treatment_total": treatment_total,
        "net_delta": net_delta,
        "unblinded_winner": unblinded_winner,
        "gate_checks": gate_checks,
        "passed": passed,
        "summary_rationale": verdict.get("summary_rationale", ""),
        "key_decisive_differences": verdict.get("key_decisive_differences", []),
    }


def format_markdown_report(result: dict[str, Any]) -> str:
    lines = [
        f"### Blind A/B Verification: `{result['skill_name']}` (`{result['scenario_id']}`)",
        "",
        f"- **Unblinded Winner**: `{result['unblinded_winner']}` | **Gate Passed**: `{result['passed']}`",
        f"- **Total Score (30 max)**: Control `{result['control_total']}` vs Treatment `{result['treatment_total']}` (**Δ {result['net_delta']:+d}**)",
        f"- **Blind Assignment**: Alpha = `{result['blind_mapping']['alpha']}`, Beta = `{result['blind_mapping']['beta']}`",
        "",
        "| Axis | Control | Treatment | Delta |",
        "|---|---:|---:|---:|",
    ]
    for axis in AXES:
        c = result["control_scores"][axis]
        t = result["treatment_scores"][axis]
        d = result["per_axis_delta"][axis]
        lines.append(f"| `{axis}` | {c} | {t} | {d:+d} |")
    if result.get("summary_rationale"):
        lines.extend(["", f"**Judge Rationale**: {result['summary_rationale']}"])
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Cryptographic Blind A/B verification engine for Agent Skills.")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_seal = sub.add_parser("seal", help="Randomize Control and Treatment into anonymous Alpha/Beta + judge prompt.")
    p_seal.add_argument("--scenario-id", required=True)
    p_seal.add_argument("--skill-name", required=True)
    p_seal.add_argument("--scenario-file", type=Path, required=True)
    p_seal.add_argument("--control-file", type=Path, required=True)
    p_seal.add_argument("--treatment-file", type=Path, required=True)
    p_seal.add_argument("--rubric-file", type=Path, default=None)
    p_seal.add_argument("--control-ref", default="")
    p_seal.add_argument("--treatment-ref", default="")
    p_seal.add_argument("--out-dir", type=Path, required=True)

    p_unblind = sub.add_parser("unblind", help="Unblind a judge verdict JSON against a sealed key.")
    p_unblind.add_argument("--sealed-key", type=Path, required=True)
    p_unblind.add_argument("--verdict", type=Path, required=True)
    p_unblind.add_argument("--judge-ref", default="")
    p_unblind.add_argument("--markdown", action="store_true", help="Emit Markdown summary instead of JSON")

    p_schema = sub.add_parser("schema", help="Print the Blind Judge structured JSON schema.")
    _ = p_schema

    args = parser.parse_args(argv)

    if args.cmd == "schema":
        print(json.dumps(JUDGE_VERDICT_SCHEMA, ensure_ascii=False, indent=2))
        return 0

    if args.cmd == "seal":
        args.out_dir.mkdir(parents=True, exist_ok=True)
        rubric_text = args.rubric_file.read_text(encoding="utf-8") if args.rubric_file else ""
        sealed_key, judge_prompt = seal_blind_pair(
            scenario_id=args.scenario_id,
            scenario_prompt=args.scenario_file.read_text(encoding="utf-8"),
            control_output=args.control_file.read_text(encoding="utf-8"),
            treatment_output=args.treatment_file.read_text(encoding="utf-8"),
            skill_name=args.skill_name,
            control_ref=args.control_ref,
            treatment_ref=args.treatment_ref,
            rubric_text=rubric_text,
        )
        key_path = args.out_dir / "sealed_key.json"
        prompt_path = args.out_dir / "judge_prompt.md"
        key_path.write_text(json.dumps(sealed_key, ensure_ascii=False, indent=2), encoding="utf-8")
        prompt_path.write_text(judge_prompt, encoding="utf-8")
        print(json.dumps({"sealed_key": str(key_path), "judge_prompt": str(prompt_path)}, ensure_ascii=False))
        return 0

    if args.cmd == "unblind":
        sealed_key = json.loads(args.sealed_key.read_text(encoding="utf-8"))
        verdict = json.loads(args.verdict.read_text(encoding="utf-8"))
        result = unblind_verdict(sealed_key, verdict, judge_ref=args.judge_ref)
        if args.markdown:
            print(format_markdown_report(result))
        else:
            print(json.dumps(result, ensure_ascii=False, indent=2))
        return 0 if result["passed"] else 1

    return 2


if __name__ == "__main__":
    raise SystemExit(main())
