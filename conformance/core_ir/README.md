# SIP 0003 · Phase 2 Core IR checks

These checks verify the [accepted SCON 0.1 native grammar](../../proposals/0003-native-source.md) and [Core IR canonicalization](../../docs/design/CORE_IR.md) with zero JSON dependencies.

## Replay

From the repository root with Python 3.10+, run:

```sh
python3 conformance/core_ir/check.py
go build -trimpath -o bin/scon-native ./cmd/scon-native
python3 conformance/core_ir/compare.py bin/scon-native
```

Pass `--print` to emit every canonical S-expression and SHA-256 digest.

## What is checked

- **Zero JSON dependency:** Asserts that Python's `json` module is never imported.
- **18 expression controls (`scon/core-expr/0.1`):** Verifies the 6 original expression digests plus `!=`, `>`, `>=`, `=>`, `<=>`, `2 * 3`, `div_floor(a, 100)`, record construction field sorting (single-line and multiline), and context-sensitive minus (`a - -3`, `a -1`).
- **5 full-system digests (`scon/core/0.1`):** Parses, binds, type-checks, frame-checks and hashes `Counter`, `Router`, `Entry`, `Scheduler` and `Price`.
- **Canonical invariance and sensitivity:** Confirms formatting, comments, CRLF, multiline braces and non-positional declaration order preserve `contract_ir_hash`, while relabeling, changing `unchanged` to `next`, or altering enum membership changes it.
- **24 negative controls:** Rejects unsupported versions, legacy JSON input, BOM, lone CR, moved clauses, missing or duplicate frames, out-of-scope `post.` references, `-0`, `01`, unary minus, chained comparisons, chained or nested multiplication, variable-by-variable multiplication, `div_floor` by zero, reserved identifiers, duplicate record entries, cyclic rules, multiline frames, inverted negative intervals and relations without postconditions.

The comparison runs all controls through the standalone Go reader. It compares source and Core digests and canonical bytes for 31 accepted cases, checks 24 rejections, and distinguishes three unsupported workloads. The boundary cases include a 4,301-digit interval and divisor, expression depth and repeated expansion of acyclic rules.
