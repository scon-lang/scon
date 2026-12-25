"""Exercise the Go executable with an independent Python reader and policy oracles."""

import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]
SCHEMA = json.loads((ROOT / "spec/schemas/scon-draft-1.schema.json").read_bytes())
Draft202012Validator.check_schema(SCHEMA)
VALIDATOR = Draft202012Validator(SCHEMA)
MAX = 2**63 - 1


def unique(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError("duplicate field")
    return obj


def number(text):
    if not re.fullmatch(r"0|[1-9][0-9]{0,18}", text) or int(text) > MAX:
        raise ValueError("invalid decimal")
    return int(text)


def compile_amount(node):
    if node == "input":
        return lambda x: x
    if isinstance(node, str):
        value = number(node)
        return lambda x: value
    op, *args = node
    if op == "if":
        _, a, b = args[0]
        left, right = compile_amount(a), compile_amount(b)
        yes, no = map(compile_amount, args[1:])
        return lambda x: yes(x) if left(x) >= right(x) else no(x)
    a, b = map(compile_amount, args)
    if op == "div_floor":
        return lambda x: a(x) // b(x)
    if op == "add":
        return lambda x: a(x) + b(x)
    if op == "sub":
        def subtract(x):
            result = a(x) - b(x)
            if result < 0:
                raise ValueError(f"negative amount at {x}")
            return result
        return subtract
    raise ValueError("unsupported operation")


def python_table(data):
    """Independent fixture reader. Only consume known, bounded test documents."""
    doc = json.loads(data.decode("utf-8"), object_pairs_hook=unique)
    err = next(VALIDATOR.iter_errors(doc), None)
    if err:
        raise ValueError(err.message)
    number(doc["revision"])
    lo, hi = (number(doc["input"][key]) for key in ("min", "max"))
    low, high = (number(doc["output"][key]) for key in ("min", "max"))
    if hi < lo or hi - lo > 1_000_000 or low > high:
        raise ValueError("invalid or unsupported interval")
    evaluate = compile_amount(doc["expression"])
    seen = set()
    for example in doc["examples"]:
        x = number(example["input"])
        if x in seen or not lo <= x <= hi or evaluate(x) != number(example["expected"]):
            raise ValueError("invalid example")
        seen.add(x)
    for x in range(lo, hi + 1):
        result = evaluate(x)
        if not low <= result <= high:
            raise ValueError(f"output outside bounds at {x}")
        yield x, result


def check_table(binary, path, oracle):
    data = path.read_bytes()
    digest = hashlib.sha256(data).hexdigest()
    command = [binary, "table", "--sha256", digest, path]
    count = 0
    with subprocess.Popen(command, stdout=subprocess.PIPE) as go:
        try:
            for x, y in python_table(data):
                line = go.stdout.readline()
                if line != f"{x},{y}\n".encode() or y != oracle(x):
                    raise ValueError(f"{path} at {x}: Go {line!r}, Python {y}, expected {oracle(x)}")
                count += 1
            if go.stdout.readline() or go.wait(timeout=10) != 0:
                raise ValueError("unexpected row or failed Go process")
        finally:
            if go.poll() is None:
                go.kill()
    return count


def check_vectors(binary, path):
    cases = json.loads((ROOT / "conformance/cases.json").read_bytes())
    for case in cases:
        lo = case.get("min", "0")
        expected = case.get("outputs", ["0"])
        doc = {
            "specification": "scon/draft-1", "profile": "integer-pricing/1",
            "rule": "test/fixture", "revision": "1", "description": case["case"],
            "input": {"name": "x", "unit": "cent", "min": lo, "max": case.get("max", "3")},
            "output": {"name": "y", "unit": "cent", "min": "0", "max": case.get("output_max", str(MAX))},
            "expression": case["expression"],
            "examples": [{"input": lo, "expected": case.get("example", expected[0])}],
        }
        path.write_text(json.dumps(doc), encoding="utf-8")
        if "error" not in case:
            n = check_table(binary, path, lambda x: int(expected[x - int(lo)]))
            if n != len(expected):
                raise ValueError(case["case"])
            continue
        p = subprocess.run([binary, "validate", path], capture_output=True, text=True, timeout=10)
        if p.returncode != 2 or case["error"] not in p.stderr or p.stdout:
            raise ValueError(f"{case['case']}: {p}")
        try:
            list(python_table(path.read_bytes()))
        except ValueError:
            continue
        raise ValueError(f"Python accepted {case['case']}")
    print(f"{len(cases)} expression and rejection cases passed")


def check_execution_bundle(binary, folder):
    root = ROOT / "examples/guarantees/discount.scon"
    pin = hashlib.sha256(root.read_bytes()).hexdigest()
    bundle = folder / "execution"
    command = [binary, "verify-all", "--sha256", pin, root]
    data = subprocess.check_output([*command, "--out", bundle], timeout=100)
    report = json.loads(data)
    if report["status"] != "EXHAUSTIVE_PASS" or report["all_match_scon"] != 1_000_001:
        raise ValueError(report)
    if (bundle / "report.json").read_bytes() != data:
        raise ValueError("saved report differs from stdout")
    extensions = {"go": "go", "python": "py", "typescript": "mts"}
    if {item["language"] for item in report["targets"]} != set(extensions):
        raise ValueError("incomplete target set")
    for item in report["targets"]:
        path = bundle / ("rule." + extensions[item["language"]])
        if hashlib.sha256(path.read_bytes()).hexdigest() != item["source_sha256"]:
            raise ValueError(f"source digest mismatch in {path}")
    replay = [*command, "--replay", bundle]
    if subprocess.check_output(replay, timeout=100) != data:
        raise ValueError("execution replay changed")
    (bundle / "rule.py").write_text('raise RuntimeError("untrusted file")', encoding="utf-8")
    bad = subprocess.run(replay, capture_output=True, timeout=100)
    if bad.returncode != 2 or bad.stdout or b"ARTIFACT_ERROR: regenerated rule.py" not in bad.stderr:
        raise ValueError("replay failed to reject altered source")
    print("Generated Go, Python and TypeScript matched SCON, replayed exactly and rejected altered source")


def check_batch_limit(binary, tmp):
    rule = ROOT / "examples/systems/batch-limit.scon"
    digest = hashlib.sha256(rule.read_bytes()).hexdigest()
    request = tmp / "queue.json"
    for depth in (0, 1, 255, 256, 257, 4096):
        request.write_text(json.dumps(str(depth)), encoding="utf-8")
        result = json.loads(subprocess.check_output(
            [binary, "typed", "eval", "--sha256", digest, rule, request], timeout=10
        ))
        if result["status"] != "OK" or result["output"] != str(min(depth, 256)):
            raise ValueError(f"incorrect batch limit at {depth}")
    report = json.loads(subprocess.check_output(
        [binary, "typed", "verify", "--sha256", digest, rule], timeout=15
    ))
    if (report["status"] != "EXHAUSTIVE_PASS" or report["completed"] != 4097
            or report["excluded_by_requires"] or len(report["coverage"]) != 3
            or any(c["checked"] != 4097 or c["failed"] for c in report["coverage"])):
        raise ValueError("incomplete batch limit evidence")
    print("Batch limit: six independent examples and three guarantees over 4,097 queue depths")


def main():
    for draft, folder in [(2, "typed"), (3, "guarantees"), (3, "systems")]:
        schema = json.loads((ROOT / f"spec/schemas/scon-draft-{draft}.schema.json").read_bytes())
        Draft202012Validator.check_schema(schema)
        validator = Draft202012Validator(schema)
        for path in (ROOT / "examples" / folder).glob("*.scon"):
            validator.validate(json.loads(path.read_bytes(), object_pairs_hook=unique))
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "scon"
        subprocess.run(["go", "build", "-o", binary, "./cmd/scon"], cwd=ROOT, check=True)
        check_vectors(binary, Path(tmp) / "case.scon")
        for name, oracle, size in [
            ("discount", lambda x: x if x < 10000 else (9*x + 9)//10, 1_000_001),
            ("shipping", lambda x: x + 500 if x < 5000 else x, 50_001),
        ]:
            count = check_table(binary, ROOT / f"examples/{name}.scon", oracle)
            if count != size:
                raise ValueError(f"{name} domain size changed")
            print(f"{name}: Go, Python and independent formula agree for all {count:,} inputs")
        check_batch_limit(binary, Path(tmp))
        check_execution_bundle(binary, Path(tmp))
        # Allow for the policy, IR, Go and joint execution checks.
        subprocess.run([sys.executable, ROOT / "tests/mcp_stdio.py", binary], check=True, timeout=290)


if __name__ == "__main__":
    main()
