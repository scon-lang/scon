"""Check the tracked Lean source and emit a reproducible axiom inventory."""
import hashlib
import json
import re
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
SOURCE = HERE / "Foundation.lean"
THEOREMS = {
    "candidate_unique", "judge_iff", "pass_append", "model_total",
    "model_deterministic", "observation_deterministic", "observation_preserves",
    "preserves", "induction_sound", "Control.reachable_safe",
    "Control.unreachable_bad", "Control.reachable_bad",
}
ALLOWED = {"propext", "Classical.choice", "Quot.sound"}


def main():
    pin = (HERE.parents[1] / "lean-toolchain").read_text().strip()
    version = subprocess.check_output(["lean", "--version"], text=True, timeout=20)
    if not version.startswith("Lean (version " + pin.removeprefix("leanprover/lean4:v") + ","):
        raise ValueError(f"expected {pin}, got {version.strip()}")
    run = subprocess.run(
        ["lean", "-DwarningAsError=true", SOURCE.name], cwd=HERE,
        capture_output=True, text=True, timeout=120,
    )
    if run.returncode or run.stderr:
        raise SystemExit(run.stdout + run.stderr)
    inventory = {}
    for line in run.stdout.splitlines():
        match = re.fullmatch(
            r"'Foundation\.([\w.]+)' (?:does not depend on any axioms|depends on axioms: \[([^\]]+)\])",
            line,
        )
        if not match:
            raise ValueError(f"unexpected Lean output: {line}")
        name, items = match.groups()
        deps = sorted(items.split(", ")) if items else []
        if name in inventory or set(deps) - ALLOWED:
            raise ValueError(f"duplicate theorem or unexpected axioms: {line}")
        inventory[name] = deps
    if set(inventory) != THEOREMS:
        raise ValueError(f"unexpected theorem inventory: {set(inventory) ^ THEOREMS}")
    print(json.dumps({
        "toolchain": pin, "source_sha256": hashlib.sha256(SOURCE.read_bytes()).hexdigest(),
        "scope": "sip-0002/elaborated-steps", "theorem_axioms": inventory,
    }, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
