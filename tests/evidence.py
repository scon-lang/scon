"""Recheck the committed Linux x86-64 Lean bundles with their pinned checker."""

import json
from pathlib import Path
import subprocess
import sys

FIXTURES = Path(__file__).resolve().parents[1] / "examples/guarantees"


def recheck(binary, action, rule, name, status):
    group = "proofs" if action == "check-proof" else "translations"
    bundle = FIXTURES / group / name
    args = [binary, action, FIXTURES / (rule + ".scon"), "--bundle", bundle]
    result = subprocess.run(args, capture_output=True, timeout=100)
    expected_exit = 0 if status == "ALL_CHECKED" else 1
    if result.returncode != expected_exit or result.stdout != (bundle / "report.json").read_bytes():
        raise RuntimeError(f"{group}/{name} replay failed: {result.stderr.decode()}")
    if json.loads(result.stdout)["status"] != status:
        raise ValueError(f"{group}/{name} expected {status}")
    print(group, name, status)


def main(binary):
    for name in ("discount", "shipping", "broken"):
        status = "UNPROVED" if name == "broken" else "ALL_CHECKED"
        recheck(binary, "check-proof", name, name, status)
        recheck(binary, "verify-ir", name, name, "ALL_CHECKED")
    for name in ("changed-threshold", "changed-check"):
        recheck(binary, "verify-ir", "discount", name, "IR_MISMATCH")


if __name__ == "__main__":
    main(Path(sys.argv[1]).resolve())
