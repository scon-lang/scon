"""Run every Python Core IR control against a prebuilt native reader."""

import hashlib
from pathlib import Path
import subprocess
import sys
import tempfile

import check


def compare(binary: Path) -> None:
    counts = {"canonical": 0, "invalid": 0, "unsupported": 0}
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "case.scon"

        def reader(raw: bytes) -> str:
            path.write_bytes(raw)
            run = subprocess.run(
                [binary, "hash", path], text=True, capture_output=True, timeout=20,
            )
            try:
                ir = check.elaborate_unit(raw)
            except (check.SconError, check.ResourceLimit) as error:
                limited = isinstance(error, check.ResourceLimit)
                if run.returncode != 2 or limited != ("UNSUPPORTED:" in run.stderr or "UNSUPPORTED (" in run.stderr):
                    raise AssertionError(f"disagreement on {raw[:100]!r}: {run.stderr}") from error
                counts["unsupported" if limited else "invalid"] += 1
                raise
            expected = (
                f"source_sha256={hashlib.sha256(raw).hexdigest()}\n"
                f"contract_ir_hash={check.digest_bytes('scon/core/0.1', ir)}\n"
                f"canonical_ir={ir}\n"
            )
            if run.returncode or run.stderr or run.stdout != expected:
                raise AssertionError(f"canonical mismatch for {raw[:100]!r}: {run.stderr}")
            counts["canonical"] += 1
            return ir

        check.main(reader)
    print("Go/Python agreement", counts)


if __name__ == "__main__":
    compare(Path(sys.argv[1]).resolve())
