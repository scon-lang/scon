"""Cross-read native catalogs and evidence using separately invoked CLIs."""

import hashlib
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
READER = ROOT / "conformance/core_ir/exchange.py"
sys.path.insert(0, str(READER.parent))
import check


def run(command, *args, code=0):
    result = subprocess.run([*command, *args], capture_output=True, timeout=20)
    if result.returncode != code or (code != 2 and result.stderr):
        raise AssertionError((args, result.returncode, result.stderr[:500], result.stdout[:500]))
    return result.stdout


def inconsistent_packet(original, old, new):
    """Negative control with valid transport digests and contradictory metadata."""
    header, contract, ref, body, _ = original.decode("ascii").splitlines()
    assert old in body
    body = body.replace(old, new, 1)
    ref = ref.rsplit(" ", 1)[0] + " " + check.digest_bytes("scon/evidence/0.1", body)
    payload = "\n".join([header, contract, ref, body, ""])
    return (payload + "exchange_id " + check.digest_bytes("scon/exchange/0.1", payload) + "\n").encode()


def test(binary, work):
    go = [binary]
    py = [sys.executable, "-B", READER]
    paths = {}
    for name in ("Counter", "Entry", "Router", "Scheduler", "Price"):
        path = work / (name + ".scon")
        path.write_bytes(getattr(check, name.upper() + "_SCON").encode())
        paths[name] = path
    counter = paths["Counter"]
    catalog = work / "contracts.catalog"
    snapshots = list(paths.values())
    catalog.write_bytes(run(py, "discover", *snapshots, counter))
    expected = run(go, "discover", *reversed(snapshots))
    assert expected == catalog.read_bytes() and len(expected.splitlines()) == 6
    run(go, "check-catalog", catalog, *snapshots)
    run(go, "check-catalog", catalog, *snapshots[:-1], code=2)
    other = work / "alias.scon"
    other.write_bytes(counter.read_bytes() + b"\n")
    for cmd in (py, go):
        assert not run(cmd, "discover", counter, other, code=2)
    packet = work / "claim.evidence"
    trace = work / "input.trace"
    lean = work / "model.lean"
    prefix = "scon-trace 0.1\nbinding tested"
    counter_ir = expected.splitlines()[1].split()[-1].decode()
    success = "0|n=0|inc|-|Ok()|n=1"
    for name, steps, verdict in [
        ("Counter", success + "\n1|n=1|inc|-|Ok()|n=2\n2|n=2|inc|-|Excluded:requires.room|n=2", "Conforms"),
        ("Counter", "0|n=2|inc|-|Excluded:requires.room|n=2", "Excluded"),
        ("Counter", "0|n=2|inc|-|?|n=1", "Violates"),
        ("Counter", "0|n=0|inc|-|Ok()|n=0", "Violates"),
        ("Counter", success + "\n1|n=1|inc|-|Ok()|?", "Incomplete"),
        ("Counter", "", "Incomplete"),
        ("Counter", "0|n=0|inc|-|Failed|?", "Violates"),
        ("Entry", "0|mode=Mode.Locked,last=0|tick|e=Event{unlock=true,now=2}|Ok()|mode=Closed,last=2", "Conforms"),
        ("Router", "0|-|choose|westReady=false|Ok(Route.East)|-", "Conforms"),
        ("Router", "0|-|choose|westReady=false|Ok(West)|-", "Violates"),
        ("Scheduler", "0|pending=4,active=true|grant|-|Ok(1)|pending=3,active=true", "Conforms"),
        ("Price", "0|-|quote|cents=1000001|Failed|?", "Invalid"),
        ("Price", "0|-|quote|cents=10000|Ok(9000)|-", "Conforms"),
    ]:
        source = paths[name]
        code = 0 if verdict == "Conforms" else 1
        pin = " " + counter_ir if name == "Counter" else ""
        trace.write_bytes((prefix + pin + "\n" + steps + "\n").replace("\n", "\r\n").encode())
        packet.write_bytes(run(go, "evidence", source, trace, code=code))
        run(go, "check-evidence", source, trace, packet, code=code)
        result = run(py, "inspect", catalog, source, packet, trace, code=code)
        assert f"reported_verdict={verdict}\n".encode() in result and b"semantic_replay=NotRun" in result
    assert b"inspection=Incomplete" in run(py, "inspect", catalog, source, packet, code=1)
    assert not run(go, "evidence", paths["Router"], "--lean", code=2)
    packet.write_bytes(run(go, "evidence", counter, "--lean", code=1))
    lean.write_bytes(run(go, "emit-lean", counter))
    run(go, "check-evidence", counter, "--lean", packet, code=1)
    assert b"reported_verdict=Open" in run(py, "inspect", catalog, counter, packet, lean, code=1)
    lean.write_bytes(lean.read_bytes() + b"\n")
    run(py, "inspect", catalog, counter, packet, lean, code=2)

    trace.write_text(prefix + "\n" + success + "\n")
    valid = run(go, "evidence", counter, trace)
    packet.write_bytes(valid)
    run(py, "inspect", catalog, other, packet, trace, code=2)
    run(go, "check-evidence", other, trace, packet, code=2)
    for bad in (expected + expected.splitlines(keepends=True)[1], expected.replace(b"0.1", b"9.9", 1)):
        catalog.write_bytes(bad)
        run(py, "inspect", catalog, counter, packet, trace, code=2)
    catalog.write_bytes(expected)
    for bad in (valid[:-1], valid + b"extra\n", valid.replace(b"Conforms", b"Violates"),
                valid.replace(b"0.1", b"9.9", 1),
                inconsistent_packet(valid, "(trace_scope 0 1)", "(trace_scope 0 0)"),
                inconsistent_packet(valid, '"caller"', '"environment"'),
                inconsistent_packet(valid, '"Observation"', '"Diagnostic"'),
                inconsistent_packet(valid, "(step_limit 1)", "(step_limit 2)"),
                inconsistent_packet(valid, '"Conforms" 1', '"Conforms" 0')):
        packet.write_bytes(bad)
        run(go, "check-evidence", counter, trace, packet, code=2)
        run(py, "inspect", catalog, counter, packet, trace, code=2)
    packet.write_bytes(valid)
    trace.write_text(prefix + "\n" + success.replace("n=1", "n=0") + "\n")
    run(go, "check-evidence", counter, trace, packet, code=2)
    run(py, "inspect", catalog, counter, packet, trace, code=2)
    # Replacing only the original file reference cannot substitute another observation.
    header, row, ref, body, _ = valid.decode("ascii").splitlines()
    ref = "replay " + hashlib.sha256(trace.read_bytes()).hexdigest() + " " + ref.split()[2]
    payload = "\n".join([header, row, ref, body, ""])
    packet.write_text(payload + "exchange_id " + check.digest_bytes("scon/exchange/0.1", payload) + "\n")
    run(py, "inspect", catalog, counter, packet, trace, code=2)
    print("Native exchange: two catalog producers, 13 replays, open obligations and rejection controls passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        test(Path(sys.argv[1]).resolve(), Path(directory))
