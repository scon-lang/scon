"""Read native discovery and unsigned evidence without invoking any producer."""

import hashlib
from pathlib import Path
import re
import sys

from check import KEYWORDS, Parser, ResourceLimit, digest_bytes, elaborate_unit, tokenize
from observations import MISSING, NAME, observations, require

LIMIT = 4 << 20
HASH = r"[a-f0-9]{64}"
NAT = r"(?:0|[1-9][0-9]{0,9})"
CONTRACT = re.compile(rf"contract 0\.1 ({NAME}) ({HASH}) ({HASH})")
SUPPORT = {"Conforms": "Observation", "Excluded": "Exclusion", "Violates": "Counterexample",
           "Invalid": "Diagnostic", "Incomplete": "Diagnostic"}


def read(path):
    with Path(path).open("rb") as f:
        raw = f.read(LIMIT + 1)
    require(len(raw) <= LIMIT, "file exceeds byte limit")
    return raw


def source(raw):
    ir = elaborate_unit(raw)
    name = ir.split(" ", 3)[2]
    core = digest_bytes("scon/core/0.1", ir)
    return name, hashlib.sha256(raw).hexdigest(), core


def discover(paths):
    snapshots = {}
    for path in paths:
        name, sha, core = source(read(path))
        row = f"contract 0.1 {name} {sha} {core}\n"
        require(snapshots.setdefault(name, row) == row, "conflicting snapshots")
    require(snapshots, "missing native source")
    catalog = "scon-catalog 0.1\n" + "".join(snapshots[k] for k in sorted(snapshots))
    require(len(catalog) <= LIMIT, "catalog exceeds byte limit")
    return catalog


def lines(raw):
    require(raw.endswith(b"\n") and b"\r" not in raw, "expected LF records")
    return raw[:-1].decode("ascii").split("\n")


def select(catalog, selected):
    header, *entries = lines(catalog)
    require(header == "scon-catalog 0.1", "unsupported catalog")
    previous = ""
    found = False
    for entry in entries:
        m = CONTRACT.fullmatch(entry)
        require(m and m[1] not in KEYWORDS and m[1] > previous,
                "invalid, duplicate or unordered catalog entry")
        previous = m[1]
        found |= m.groups() == selected
    require(found, "selected source and Core identities absent from catalog")


# Only printable ASCII atoms occur in the closed replay profile. Consume the
# whole body, including diagnostics, with no generic expression evaluator.
RECEIPT = re.compile(
    rf'\(receipt_body "0\.1" "({HASH})" "({HASH})" "({HASH})" "({HASH})" '
    rf'"trace-conformance/({NAME})" \(trace_scope 0 ({NAT})\) "Replay" "([A-Za-z]+)" '
    rf'({NAT}) \(excluded((?: {NAT})*)\) \((none|some {NAT})\) '
    r'\(failure "([A-Za-z0-9_. -]*)"\) \(reason "([A-Za-z0-9_. -]*)"\) '
    r'\(tool "scon-native/replay/0\.1"\) '
    r'\(trust "caller-supplied capture, projection and ordering; conditional on observed pre-state"\) '
    rf'\(step_limit ({NAT})\) \(premises(.*)\) \(support "([A-Za-z]+)"\)\)'
)
PREMISE = re.compile(rf' \(premise ({NAT}) "(caller|environment)" "({NAME})" "(Failed|Observed)"\)')


def check_premises(text, features, steps, end, excluded):
    expected = {}
    for name, f in features.items():
        expected[name] = [(owner, label) for kind, owner in
                          (("assume", "environment"), ("requires", "caller"))
                          for label in sorted(i["label"] for i in f["items"] if i["kind"] == kind)]
    failures = {}
    pos = 0
    for i, step in enumerate(steps[:end + 1]):
        # A broken step may stop before admission. A continuous step may not.
        if i == end and pos == len(text):
            break
        for owner, label in expected[step.feature]:
            m = PREMISE.match(text, pos)
            require(m and (int(m[1]), m[2], m[3]) == (i, owner, label), "wrong premise list")
            pos = m.end()
            if m[4] == "Failed":
                phase = "assume" if owner == "environment" else "requires"
                failures[i] = f"{phase}.{label}"
                break
    require(pos == len(text) and list(failures) == excluded, "exclusions disagree with premises")
    for i, step in enumerate(steps[:end]):
        require(step.index == i and MISSING not in (step.pre, step.inputs, step.reply, step.post),
                "incomplete prefix")
        require(i == 0 or steps[i-1].post == step.pre, "discontinuous prefix")
        if i in failures:
            require(step.pre == step.post and step.reply == f'(excluded "{failures[i]}")',
                    "unclean exclusion in prefix")
        else:
            require(step.reply.startswith("(ok "), "missing success in prefix")
    return failures


def replay(body, selected, unit, trace):
    m = RECEIPT.fullmatch(body)
    require(m, "invalid receipt grammar")
    (core, sha, binding, trace_id, name, end, verdict, count, excluded, stop,
     failure, reason, limit, premises, support) = m.groups()
    require((name, sha, core) == selected, "wrong receipt contract")
    require(SUPPORT.get(verdict) == support, "wrong verdict or support")
    end, count, limit = int(end), int(count), int(limit)
    indices = [int(i) for i in excluded.split()]
    complete = verdict in ("Conforms", "Excluded")
    if complete:
        require(limit > 0 and stop == "none" and end == limit, "invalid complete scope")
    else:
        require(stop == f"some {end}" and (end < limit or
                (limit == end == 0 and verdict == "Incomplete")), "invalid broken scope")
    require(count + sum(i < end for i in indices) == end, "incorrect coverage")
    if complete:
        require((count > 0) == (verdict == "Conforms"), "vacuous conformance")
    require(bool(failure) == (verdict in ("Excluded", "Violates", "Invalid"))
            and bool(reason) == (verdict != "Conforms"), "inconsistent diagnostics")
    actual_binding, actual_trace, steps = observations(trace, unit, core)
    require((binding, trace_id, limit) == (actual_binding, actual_trace, len(steps)),
            "binding, trace or step count mismatch")
    features = {d["name"]: d for d in unit["decls"] if d["kind"] == "feature"}
    failures = check_premises(premises, features, steps, end, indices)
    if verdict == "Excluded":
        require(failure == failures[0], "wrong first exclusion")
    print(f"inspection=Structural\nmethod=Replay\nreported_verdict={verdict}\ncoverage={end}/{limit}\nconforming={count}")
    print(f"excluded={len(indices)}\nbreak={stop}\nfailure={failure}\nreason={reason}")
    print(f"binding_id={binding}\ntrace_id={trace_id}\nsemantic_replay=NotRun")
    return 0 if verdict == "Conforms" else 1


def inspect(catalog, contract, packet, artifact):
    raw = read(contract)
    selected = source(raw)
    select(read(catalog), selected)
    entries = lines(read(packet))
    require(len(entries) >= 5 and entries[0] == "scon-evidence 0.1", "invalid evidence header")
    require(entries[1] == "contract 0.1 " + " ".join(selected), "wrong packet contract")
    payload = "\n".join(entries[:-1]) + "\n"
    require(entries[-1] == "exchange_id " + digest_bytes("scon/exchange/0.1", payload),
            "wrong exchange ID")
    replay_ref = re.fullmatch(rf"replay ({HASH}) ({HASH})", entries[2])
    lean_ref = re.fullmatch(rf"lean scon-native-lean4/0\.2 leanprover/lean4:v4\.19\.0 ({HASH}) Open",
                            entries[2])
    require(replay_ref or lean_ref, "unsupported evidence method or version")
    if replay_ref:
        require(len(entries) == 5 and replay_ref[2] == digest_bytes("scon/evidence/0.1", entries[3]),
                "wrong receipt ID or extra record")
    else:
        goals = entries[3:-1]
        require(all(re.fullmatch(rf"obligation {NAME}", goal) for goal in goals)
                and len(set(goals)) == len(goals) and goals[0] == "obligation init_fits",
                "invalid obligation list")
    if artifact is None or not Path(artifact).exists():
        print("inspection=Incomplete\nreason=missing supporting artifact")
        return 1
    data = read(artifact)
    require(hashlib.sha256(data).hexdigest() == (replay_ref or lean_ref)[1],
            "supporting artifact digest mismatch")
    if replay_ref:
        unit = Parser(tokenize(raw)).parse_unit()
        return replay(entries[3], selected, unit, data)

    # Look only at metadata and the theorem inventory. Never execute the file.
    name, sha, core = selected
    lean = data.decode("utf-8")
    prefix = (f"import Std\n\n-- scon-native-lean4/0.2 · system {name}\n"
              f"-- contract_ir_hash: {core}\n-- source_sha256:    {sha}\n")
    require(lean.startswith(prefix), "wrong Lean source identity")
    names = re.findall(rf"^theorem ({NAME}) ", lean, re.MULTILINE)
    require(goals == ["obligation " + n for n in names],
            "obligations differ from Lean artifact")
    print(f"inspection=Structural\nmethod=LeanGeneration\nreported_verdict=Open\nobligations={len(names)}\nkernel_check=NotRun")
    return 1


def main(args):
    if args[:1] == ["discover"] and len(args) > 1:
        sys.stdout.buffer.write(discover(args[1:]).encode("ascii"))
        return 0
    if args[:1] == ["inspect"] and len(args) in (4, 5):
        return inspect(*args[1:4], args[4] if len(args) == 5 else None)
    raise ValueError("usage: exchange.py discover FILE... | inspect CATALOG SOURCE PACKET [ARTIFACT]")


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except (ValueError, ResourceLimit, OSError) as exc:
        print(f"inspection=Invalid: {exc}", file=sys.stderr)
        sys.exit(2)
