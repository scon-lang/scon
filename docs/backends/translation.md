# Checking a SCON translation with Lean 4

The translation checker answers one question. Does this particular stack program preserve the decoded [Draft 3 rule](../../spec/language/draft-3.md), including the checks that can withhold its result?

Use the [policy checker](lean4.md) to ask whether the rule satisfies its guarantees. Match the contract digests across both reports before using them together. The team still needs to review the rule against an independent policy.

The [cross-language runner](multilang.md) accepts a translation bundle and rechecks it before generating or testing Go, Python and TypeScript functions.

## Reproduce the examples

Build from the repository root with Go 1.25 or newer. Checking requires the local [pinned Lean toolchain](../../lean-toolchain). Generating IR works without Lean.

```sh
go build -o bin/scon ./cmd/scon
root=examples/guarantees
rule="$root/discount.scon"
./bin/scon generate "$rule" --target ir > discount.ir.json
./bin/scon verify-ir "$rule" --ir discount.ir.json --out discount-translation
./bin/scon verify-ir "$rule" --bundle discount-translation
```

Omit `--ir` to check a fresh compilation in memory. Use `--sha256 DIGEST` to pin the input contract. Omit `--out` to receive just the JSON report on stdout. An output directory must be new and its parent must exist.

| Source and candidate | Policy check on source | Translation report | Interpretation |
| --- | --- | --- | --- |
| Discount | [7 of 7](../../examples/guarantees/proofs/discount/report.json) | [ALL_CHECKED](../../examples/guarantees/translations/discount/report.json) | The amount, named checks and decision agree for all inputs. |
| Shipping | [4 of 4](../../examples/guarantees/proofs/shipping/report.json) | [ALL_CHECKED](../../examples/guarantees/translations/shipping/report.json) | The shipping rule also compiles faithfully. |
| Faulty discount | [5 of 7](../../examples/guarantees/proofs/broken/report.json) | [ALL_CHECKED](../../examples/guarantees/translations/broken/report.json) | Both models preserve a defect in the original rule. [Enumeration](../../examples/guarantees/evidence/broken.json) catches it. |
| Discount with changed IR threshold | 7 of 7 | [IR_MISMATCH](../../examples/guarantees/translations/changed-threshold/report.json) | The IR body starts the discount one cent late. |
| Discount with changed IR postcondition | 7 of 7 | [IR_MISMATCH](../../examples/guarantees/translations/changed-check/report.json) | The calculation is unchanged. The candidate now requires a net price of HKD 90.01 at the threshold. |

Replay either of the following separately. Each command intentionally exits 1.

```sh
./bin/scon verify-ir "$rule" --bundle "$root/translations/changed-threshold"
./bin/scon verify-ir "$rule" --bundle "$root/translations/changed-check"
```

Both counterexamples use input coefficient 10000, meaning HKD 100.00 at scale 2. The source decision accepts 9000. The first candidate computes 10000 and the second computes 9000. Both candidates reject the transaction at `ensures.threshold_price`. An `ir_body_coefficient` is diagnostic data. When `ir_first_failed_check` is present, withhold the amount.

## What Lean checks

1. The [Go compiler](../../internal/stackir/compile.go) lowers a validated contract to a JSON stack program. The [IR validator](../../internal/stackir/validate.go) checks the format, exact contract digest, ports, check identifiers, stack types and instruction restrictions.
2. The [Lean model](../../internal/lean4/Translation.lean) defines a typed source expression evaluator, a stack machine and an independent compiler. It reads both documents as JSON data during elaboration. The compiler theorem uses induction over the source expression. For any existing stack and any continuation, the compiled code pushes the reference value and leaves the old stack underneath it.
3. The theorem `rule_correct` extends the result to the numeric body and the ordered list of named Boolean checks. The theorem `decision_correct` applies the inclusive input bounds and selects the first failed check or the accepted amount.
4. For the [actual program](../../examples/guarantees/translations/discount/program.ir.json), `artifact_matches` checks equality with the independent compiler's result. The [generated proof](../../examples/guarantees/translations/discount/Contract.lean) then derives `translation_correct` and `decision_equivalent` for every integer input coefficient, including the out-of-domain decision. This proof does not enumerate inputs.
5. The [runner](../../internal/lean4/translation.go) credits a theorem only after a clean check with the expected axiom reports. The permitted foundations are propext, Classical.choice and Quot.sound. Byte equality only determines which proof to try first. A failed proof attempt cannot establish the opposite conclusion.

The [independent discount test](../../conformance/compiled_discount_policy.lean) also proves that this specific compiled program accepts every input from 0 through 1,000,000 inclusive and returns the following independently written price in cents. This test runs separately from the six general and artifact theorems in the positive report.

```text
x                         if x <= 9999
(9 * x + 9) div 10        otherwise
```

Run `SCON_REQUIRE_LEAN=1 go test -count=1 ./internal/lean4 ./internal/stackir` to require the pinned checker and run the policy test, positive cases and mutation tests.

## Stack format scon-stack/1

The [example program](../../examples/guarantees/translations/discount/program.ir.json) shows the complete wire format. Each program is a UTF-8 JSON object up to 256 KiB with exactly six fields. The field `format` is `scon-stack/1`. The field `contract_sha256` is the lowercase digest of the exact source bytes. The fields `input` and `output` repeat the declared numeric types and bounds. The field `body` is a list of instruction strings. The field `checks` is an ordered list of objects with `id` and `code`. Duplicate fields and unknown instructions are invalid.

A code sequence starts with an empty stack. The body must finish with one number. Each check must finish with one Boolean. The table lists operands in push order, with the top of the stack on the right.

| Instruction | Operands | Result |
| --- | --- | --- |
| `input`, `output` | None | The input or body coefficient. Output is available only in postconditions and invariants. |
| `push:N` | None | Canonical nonnegative base-10 integer up to 9223372036854775807 |
| `true`, `false` | None | Boolean constant |
| `dup` | a | a, a |
| `add`, `sub`, `mul`, `div` | a, b | Exact integer sum, difference, product or floor quotient. Division must immediately follow a positive literal push. |
| `ge`, `eq_num` | a, b | Numeric comparison a ≥ b or a = b |
| `eq_bool`, `and`, `not` | Two flags, or one for negation | Boolean equality, conjunction or negation |
| `select` | p, yes, no | The first alternative when p is true, otherwise the second. Both alternatives have the same stack type. |

The source subset permits standalone Integer, Decimal and Money ports, numeric and Boolean literals, addition, subtraction, comparisons, Boolean operations, conditionals, fixed currency comparison and `discount_floor` with a literal Decimal rate. A 0.10 discount on a price already on the stack appends `dup push:10 mul push:100 div sub`. All arithmetic uses exact integer coefficients. The Draft 3 type checker enforces scales and currencies before lowering. Imports, records, date operations and dynamic rates are outside this preview.

Checks run in phase order `requires`, `ensures`, `invariants`, with ASCII name order in each phase. IDs have the form `phase.name`. The model computes a complete vector of predicate values, even for an excluded input. This is possible because supported operations are pure and total. The final decision uses only the bounds and first failed check. The theorem covers that observable decision. It makes no claim about execution order, short-circuit traces or cost in an implementation.

## Reading a report

| Status | Meaning |
| --- | --- |
| ALL_CHECKED | Lean certified the reference translation and its consequences for this decoded program. |
| IR_MISMATCH | Lean proved structural inequality with the reference translation. A semantic counterexample is included only when separately certified. Even equivalent optimizations can differ structurally. |
| INVALID_IR | The provided file failed format, digest, port or stack validation. |
| UNSUPPORTED | The contract is outside the translation subset. |
| INCONCLUSIVE | The proof failed to complete cleanly, the toolchain was unavailable or a resource limit was reached. |

For a differing artifact, a [diagnostic probe](../../internal/stackir/probe.go) tries at most 64 in-range inputs around constants and bounds. It considers only inputs accepted by the source. Lean must independently prove the observed body values and exact differing decisions before a witness is published. A renamed check may give only `artifact_differs`. Without a witness, the behavioral impact remains open.

The CLI exits 0 on ALL_CHECKED, 1 on any other report status and 2 on usage, loading or bundle errors. Checking has a 60-second deadline and bounded diagnostics. The checked bundles contain the original `contract.scon`, exact `program.ir.json`, generated `Contract.lean`, `lean-toolchain` and `report.json`. Replay uses the saved IR as data, regenerates Lean from the supplied root, runs the checker and compares each expected file byte for byte. It never executes a proof from the supplied directory. A digest identifies content. Retain trusted digests separately for approval and use the same recorded checker build for exact replay.

The proofs start at decoded Lean values. They rely on the loader and range checks, faithful JSON reading and reification, the mathematical models and a trusted Lean installation. They establish the result for this artifact. The Go compiler implementation as a whole, the interpreter, emitted native code, PHP behavior, deployed services and business approval remain outside the theorem.

## Agent interface

Start `./bin/scon typed mcp examples/guarantees/discount.scon`. Pass only the `contract_sha256` from `describe_typed_contract` to each tool. The read-only tool `generate_stack_ir` returns the JSON program as source text. The tool `verify_stack_ir` checks a freshly generated program and returns the report. Compare `ir_sha256` with the digest of the exact returned source bytes. Agents can use `prove_typed_contract` for policy obligations and `verify_typed_contract` for bounded enumeration. The CLI accepts a local candidate via `--ir`. The MCP tools accept no client paths, executable code or arbitrary tactics.
