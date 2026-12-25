# Lean 4 backend for SCON Draft 3

This preview generates Lean definitions, attempts proofs and checks them locally. A PROVED entry applies to a named theorem about the exact generated model under the recorded assumptions. The SCON reader, translator, executable interpreter, application bindings, Go and PHP code, compilers, deployed binaries and business approval remain outside that theorem.

Use [translation verification](translation.md) separately to check that the actual stack IR preserves a decoded rule and its named checks. A faithful translation can preserve a faulty policy.

## Try it

Build with Go 1.25 or later. Generation works without Lean. Proof checking requires the local version pinned in [lean-toolchain](../../lean-toolchain), Lean 4.19.0 with its bundled Std library. The checker looks first in the installed Elan toolchains under ELAN_HOME or ~/.elan and then for a lean executable on PATH. It checks the version before attempting proofs. The tool never installs a checker or sends a contract to a service.

```sh
go build -o bin/scon ./cmd/scon
rule=examples/guarantees/discount.scon
./bin/scon generate "$rule" --target lean4
./bin/scon prove "$rule" --out discount-proof
./bin/scon check-proof "$rule" --bundle discount-proof
```

Choose a new directory for each run, under an existing parent. Omit `--out` to receive only the report on stdout. Use `--sha256 DIGEST` to require an exact root snapshot. To replay a completed bundle independently of the working copy, use its `contract.scon` as the root and verify the digest against a trusted record.

| Example | Checked source | Report | What happened |
| --- | --- | --- | --- |
| Discount | [Contract.lean](../../examples/guarantees/proofs/discount/Contract.lean) | [7 of 7](../../examples/guarantees/proofs/discount/report.json) | Five policy properties and two domain checks |
| Shipping | [Contract.lean](../../examples/guarantees/proofs/shipping/Contract.lean) | [4 of 4](../../examples/guarantees/proofs/shipping/report.json) | Two policy properties and two domain checks |
| Faulty discount | [Checked.lean](../../examples/guarantees/proofs/broken/Checked.lean) | [5 of 7](../../examples/guarantees/proofs/broken/report.json) | Threshold price and discount applicability remain unproved |

The faulty contract illustrates why a failed proof and a counterexample are different. A tactic can fail even on a true proposition. In this case, [the enumeration report](../../examples/guarantees/evidence/broken.json) independently locates the wrong price at HKD 100.00.

```sh
./bin/scon prove examples/guarantees/broken.scon
./bin/scon typed verify examples/guarantees/broken.scon
```

Both commands intentionally exit 1. The first reports UNPROVED. The second reports MISMATCH and shows the reproducible input.

## How a rule becomes a theorem

1. The existing [Draft 3 loader](../../spec/language/draft-3.md) checks the snapshot, validates types and ranges, and executes the examples. The [Lean generator](../../internal/lean4/generate.go) reads those same immutable contract bytes and translates expressions symbolically. Example outputs do not become assumptions.
2. The generator represents a numeric value as an exact integer coefficient. HKD 100.01 becomes 10001 at scale 2. A literal rate of 0.10 becomes 10 divided by 100. The model uses signed Int arithmetic so a negative intermediate cannot silently saturate to zero. The reader is trusted to enforce the SCON range and scale rules.
3. The `admitted` predicate conjoins the closed input bounds and every named requirement. Requirements are premises. The separate `domain_witness` theorem checks that the first example input actually satisfies those premises. The checker withholds all proof credit without this witness.
4. The `evaluate` definition models the rule. The generator creates one output-range theorem and a theorem for each postcondition and invariant. Statements quantify over every admitted integer. Currency equality compares the declared Money tags. It cannot establish what currency a caller actually supplied to a production service.
5. The generator tries simplification, case splits and integer arithmetic with Lean's omega tactic. The proof attempt is deterministic and uses no remote agent. The [checker](../../internal/lean4/check.go) submits only regenerated source to Lean in a temporary directory. It expects a successful process, no errors or warnings and the exact set of axiom reports. The only accepted foundations are propext, Classical.choice and Quot.sound. Each theorem lists its dependencies when nonempty. An unexpected axiom or a placeholder such as sorryAx cannot receive PROVED.
6. If any proof attempt fails, the checker can credit a subset only after generating a second, self-contained file with the surviving theorems and checking it again from scratch.

For the discount, the model subtracts the rounded-down discount from the original price. A separate [hand-written policy test](../../conformance/discount_policy.lean) defines the net price using the ceiling of nine tenths instead. It checks the following relationship for every integer x from 0 to 1,000,000 inclusive.

```text
admitted(x) and evaluate(x) = (if x <= 9999 then x else (9*x + 9) div 10)
```

This additional theorem uses the full independent range, so narrowing the generated admission predicate can break the test. It is a regression check for this one example, separate from the seven generated obligations. The test also checks that the same policy proof fails on the intentionally faulty model.

## Scope and status

The backend accepts standalone Draft 3 rules with numeric input and output (Integer, Decimal or Money), at most 64 declared properties, numeric literals, addition, subtraction, comparisons, Boolean operators, conditionals, same_currency and discount_floor with a literal Decimal rate. It rejects unsupported constructs and multi-contract graphs as a whole. In particular, the [composed checkout example](../../examples/guarantees/checkout.scon) remains outside this preview.

| Report status | Meaning |
| --- | --- |
| ALL_CHECKED | All emitted theorems have a clean Lean check. Only the named properties and model are covered. |
| UNPROVED | At least one obligation remains open. Inspect the diagnostic and the checked subset. |
| INCONCLUSIVE | The checker, witness, required evidence or toolchain was unavailable or unreliable. No theorem receives proof credit. |
| UNSUPPORTED | The input exceeds this backend's translation subset. |

Axiom checks and the process version check assume a trusted local Lean installation and standard library. Execution has a 30-second overall deadline, a heartbeat limit per Lean declaration and a bounded diagnostic buffer. The CLI exits 0 for successful generation or ALL_CHECKED, 1 for a blocking proof report and 2 for usage, loading or artifact errors.

## Replaying evidence

- `contract.scon` contains the root bytes. `lean-toolchain` selects the pinned version.
- `Contract.lean` contains all attempted proofs. For a partial result only `Checked.lean` contains the accepted subset. Use the report's checked_source_sha256 to identify the exact checked source.
- `report.json` records identifiers, source hashes, tool versions, premises, theorem statements, dependencies and statuses. A report alone is not a proof.
- `check-proof` regenerates and rechecks from the supplied SCON file, then compares every expected file byte for byte. It never evaluates Lean text supplied by the bundle. Exact replay requires the same recorded Lean build and diagnostics. When changing platform or toolchain, create a fresh bundle and review it separately.

## Agent interface and tests

A Draft 3 MCP server exposes `generate_lean_definition` and `prove_typed_contract`. Each takes only the root contract_sha256 returned by `describe_typed_contract`. The first returns the generated source with proof attempts. The second returns the checked report. Neither accepts an executable, path, tactic or raw Lean code. Inspect the report status even when the tool call succeeds. Use the separate `verify_typed_contract` tool to look for counterexamples through finite enumeration.

Run `SCON_REQUIRE_LEAN=1 go test -count=1 ./internal/lean4` to require the real checker, including the independent policy check, the negative control and a domain too large for the enumerator. Without that setting Go skips the local Lean integration tests if the pinned toolchain is unavailable. The existing Python conformance suite checks the MCP binding.
