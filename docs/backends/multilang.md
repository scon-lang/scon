# Comparing Go, TypeScript and Python

One [Draft 3 contract](../../examples/guarantees/discount.scon) defines the rule. The [generators](../../internal/multilang/generate.go) consume the same validated [stack program](translation.md). The [comparison runner](../../internal/worker/verify.go) runs each language in its own local process. It checks every decision against the SCON interpreter and records whether the implementations agree with each other.

## Run the comparison

From the repository root, build with Go 1.25 or newer. Execution also needs Python 3.10+ on PATH as `python3` and Node.js with TypeScript type stripping on PATH as `node`. The saved reports used Go 1.27.5 on Linux amd64, Node.js 24.11.1 and Python 3.10.12.

```sh
go build -o bin/scon ./cmd/scon
rule=examples/guarantees/discount.scon
./bin/scon verify-all "$rule" --out discount-run
./bin/scon verify-all "$rule" --replay discount-run
```

Use a new directory under an existing parent. Omit `--out` for a report on stdout only. To pin the input, pass `--sha256 DIGEST` before the contract path. The individual commands `verify-go`, `verify-typescript` and `verify-python` require only the selected runtime. The [Go-only command](go.md) retains its original report format.

The default run compiles the contract to IR locally. Both generation and verification also accept one of two alternate sources of IR.

* `--ir PROGRAM.json` requires the same decoded instructions, ports and ordered checks as a fresh compilation. Reformatting changes the recorded byte digest.
* `--bundle DIR` additionally replays the [Lean translation evidence](translation.md) before using that program. It requires the [pinned checker](../../lean-toolchain) and ALL_CHECKED. This step is separate from proving the rule's [business guarantees](lean4.md).

```sh
./bin/scon verify-all "$rule" --bundle examples/guarantees/translations/discount
./bin/scon verify-all examples/guarantees/broken.scon
```

The second command intentionally exits 1. All three languages reproduce a rule that starts the discount one cent late. At HKD 100.00, `ensures.threshold_price` fails and all three withhold the amount. Inspect the [counterexample](../../examples/guarantees/evidence/multilang/broken.json).

## Use the generated functions

Each file stands alone. Generate one language without starting any runtime or proof checker.

```sh
./bin/scon generate "$rule" --target go
./bin/scon generate "$rule" --target typescript
./bin/scon generate "$rule" --target python
```

The contract declares the currency and scale. Here the caller passes 10000 cents and receives 9000. Verify the boundary units before calling the function. Always inspect the status before consuming an output. Zero is a valid price.

| Target | Call | Amount on OK | First failed property |
| --- | --- | --- | --- |
| [Go](../../examples/guarantees/go/discount/rule.go) | `rule.Evaluate(10000)` | `*d.Output` as int64 | `d.FailedCheck` |
| [TypeScript](../../examples/guarantees/typescript/discount/rule.mts) | `evaluate(10000n)` | `d.output` as bigint | `d.failedCheck` |
| [Python](../../examples/guarantees/python/discount/rule.py) | `evaluate(10000)` | `d.output` as int | `d.failed_check` |

Statuses are OK, OUT_OF_DOMAIN, PRECONDITION_FAILED and GUARANTEE_VIOLATION. The last two identify the first failed check. A failed call omits the output in TypeScript, uses None in Python and nil in Go.

TypeScript rejects JavaScript numbers at the boundary. Supply a bigint, including when decoding a decimal integer string from JSON. Python rejects booleans, floats and strings. Inputs and outputs in evidence use decimal strings so a JSON consumer can preserve large coefficients. The discount uses exact nonnegative integer division in each implementation.

Try the generated Python and TypeScript together after the first command block.

```sh
(
  cd discount-run
  python3 -B -c 'from rule import evaluate; print(evaluate(10000))'
  node --experimental-strip-types --input-type=module -e 'import { evaluate } from "./rule.mts"; console.log(evaluate(10000n))'
)
```

The Node.js driver runs the emitted TypeScript directly with type annotations stripped. Static type checking is separate. With a local TypeScript compiler, use `tsc --strict --noEmit --target ES2022 --module NodeNext discount-run/rule.mts`.

## Read the evidence

A complete row contains the same input from each requested worker. The comparison includes status, output presence and value, and first failed property. Inputs are visited in ascending order, including both endpoints. Each report records the contract and IR hashes, source and driver hashes, runtime versions and the Go comparison binary hash when present.

| Field | What it counts |
| --- | --- |
| `planned`, `visited` | Declared domain size and complete input rows |
| `implementations_agree` | Rows where all selected implementations returned the same decision |
| `all_match_scon` | Rows where every implementation matched the reference decision |
| `targets[].matching_scon_decisions` | Per-language agreement with SCON |
| `scon_accepted`, `scon_excluded_by_requires`, `scon_guarantee_violations` | The interpreter's three possible outcomes inside the domain |

**EXHAUSTIVE_PASS** requires every planned row, complete agreement, at least one accepted input, zero guarantee violations and clean exits from all workers. A failed requirement is a valid exclusion when all implementations reject it consistently.

**MISMATCH** blocks a different decision or a shared guarantee violation. The report prioritizes the first observed translation discrepancy over a shared violation. The [mutation test](../../internal/multilang/generate_test.go) changes only the TypeScript calculation from `>=` to `>`. Go and Python accept 9000 at 10000. TypeScript rejects the transaction. That single discrepancy changes the result for the entire run.

**INCONCLUSIVE** blocks an unavailable runtime, process failure, incomplete or out-of-order output, cancellation or timeout. The shared execution deadline is 90 seconds. The [interpreter limits](../../spec/language/draft-3.md) allow at most 1,000,001 inputs and 64,000,000 expanded expression nodes across the domain. The runner never silently drops a language or switches to sampling. The CLI exits 0 on success, 1 for a blocking result and 2 for invalid usage, generation or artifact errors.

## Replay and scope

The directory contains `contract.scon`, `program.ir.json`, `rule.go`, `rule.mts`, `rule.py` and `report.json`. Replay uses the supplied contract and saved IR as data. It regenerates the implementations, runs them in private temporary directories, then compares all six expected files byte for byte. It never executes source files from the evidence directory. Keep a trusted contract digest separately. Exact replay requires the same recorded builds. Use a new run when changing runtimes. Replay covers execution only. Preserve the separate Lean bundle to repeat its proof check.

The [drivers](../../internal/worker/drivers) use fixed commands, minimal environments and local tools. Temporary directories are removed after execution. The Go build cache can retain artifacts. A trusted host and toolchains are assumed. No operating-system sandbox is provided. The evidence applies to this finite domain and these generated artifacts. It does not certify edited applications, external PHP behavior or deployed binaries.

## Agent interface

Start `./bin/scon typed mcp examples/guarantees/discount.scon`. Call `describe_typed_contract`, then pass its `contract_sha256` as the sole argument to each tool.

* `generate_go_implementation`, `generate_typescript_implementation` and `generate_python_implementation` return source text with the generator ID and digests.
* `verify_generated_implementations` regenerates all three and returns the joint execution report. Compare the per-language digests to the generated sources and inspect the business status.
* `verify_stack_ir` and `prove_typed_contract` return separate translation and policy evidence.

The tools accept no client paths, source code, runtime flags or commands.
