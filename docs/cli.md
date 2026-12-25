# SCON CLI and MCP guide

Run the commands from the repository root. Use a new directory for each saved run. The examples use public fixtures.

## One contract in Go, TypeScript and Python

Run the [cross-language comparison](backends/multilang.md) with Go 1.25 or later, Python 3.10 or later and a Node.js runtime that accepts `--experimental-strip-types`. The example reports use Node.js 24.11.1.

```sh
go build -o bin/scon ./cmd/scon
rule=examples/guarantees/discount.scon
./bin/scon verify-all "$rule" --out discount-run
./bin/scon verify-all "$rule" --replay discount-run
```

Pick a new directory for `--out`. The bundle contains the contract, stack program, three source files and a JSON report. Replay regenerates the code and rechecks each expected file. Use `generate "$rule" --target python`, `--target typescript` or `--target go` with the CLI to print one implementation.

| Rule | Go | TypeScript | Python | Execution report |
| --- | --- | --- | --- | --- |
| Discount | [rule.go](../examples/guarantees/go/discount/rule.go) | [rule.mts](../examples/guarantees/typescript/discount/rule.mts) | [rule.py](../examples/guarantees/python/discount/rule.py) | [1,000,001 inputs passed](../examples/guarantees/evidence/multilang/discount.json) |
| Shipping | [rule.go](../examples/guarantees/go/shipping/rule.go) | [rule.mts](../examples/guarantees/typescript/shipping/rule.mts) | [rule.py](../examples/guarantees/python/shipping/rule.py) | [1,000,001 inputs passed](../examples/guarantees/evidence/multilang/shipping.json) |
| Faulty discount | [rule.go](../examples/guarantees/go/broken/rule.go) | [rule.mts](../examples/guarantees/typescript/broken/rule.mts) | [rule.py](../examples/guarantees/python/broken/rule.py) | [One shared violation at HKD 100.00](../examples/guarantees/evidence/multilang/broken.json) |

## Generate a Go rule and test every input

The [Go backend](backends/go.md) turns a standalone numeric Draft 3 rule into a Go package. The generated function needs no SCON Protocol runtime. With a local Go 1.25 or newer, run these commands from the project root.

```sh
go build -o bin/scon ./cmd/scon
rule=examples/guarantees/discount.scon
./bin/scon generate "$rule" --target go
./bin/scon verify-go "$rule"
```

Inspect the [discount function](../examples/guarantees/go/discount/rule.go) and [execution report](../examples/guarantees/go/discount/report.json). The checker compiles freshly generated Go, visits all 1,000,001 subtotals and compares the status, amount and first failed check with the SCON interpreter. The [faulty rule](../examples/guarantees/go/broken/report.json) demonstrates why matching decisions alone are insufficient. Both sides reject a valid order at HKD 100.00, so the check blocks.

With Lean 4.19.0 installed, add `--bundle examples/guarantees/translations/discount` to either command to recheck the translation proof before using the saved IR. The proof covers the modeled stack program. The Go report records execution evidence for a specific build.

## Generate and check Lean 4 proofs

The [Lean backend](backends/lean4.md) supports standalone numeric Draft 3 contracts. Generation needs Go 1.25 or later. Proof checking also needs Lean 4.19.0 installed locally.

```sh
go build -o bin/scon ./cmd/scon
./bin/scon generate examples/guarantees/discount.scon --target lean4
./bin/scon prove examples/guarantees/discount.scon --out discount-proof
./bin/scon check-proof examples/guarantees/discount.scon --bundle discount-proof
```

Inspect the [generated definitions and proofs](../examples/guarantees/proofs/discount/Contract.lean) and [seven checked theorems](../examples/guarantees/proofs/discount/report.json). The [faulty rule](../examples/guarantees/proofs/broken/report.json) leaves two obligations unproved. These results cover the generated mathematical model.

### Does compilation preserve the rule?

The [translation checker](backends/translation.md) compares an actual stack program with a second compiler defined in Lean. For the [discount](../examples/guarantees/translations/discount/report.json), Lean proves that the decoded program preserves the amount, all named checks and the final decision for every input. The guarantee ends at the modeled stack machine.

```sh
rule=examples/guarantees/discount.scon
./bin/scon generate "$rule" --target ir
./bin/scon verify-ir "$rule" --out discount-translation
./bin/scon verify-ir "$rule" --bundle discount-translation
./bin/scon verify-ir "$rule" --bundle examples/guarantees/translations/changed-check
```

The last command intentionally exits 1. At HKD 100.00, both calculations produce HKD 90.00. A [changed postcondition](../examples/guarantees/translations/changed-check/report.json) makes the candidate reject that price. Conversely, [faithfully compiling a faulty rule](../examples/guarantees/translations/broken/report.json) passes the translation check. Run both `prove` and `verify-ir` on the same contract digest.

## Draft 3 preview · contract guarantees

The [guarantees specification](../spec/language/draft-3.md) adds named preconditions, postconditions and invariants. Try two [discount rules](../examples/guarantees) that pass identical examples at HKD 99.99 and HKD 100.01. Only the corrected rule charges HKD 90.00 at exactly HKD 100.00.

```sh
go build -o bin/scon ./cmd/scon
./bin/scon typed check examples/guarantees/broken.scon
./bin/scon typed verify examples/guarantees/broken.scon
./bin/scon typed verify examples/guarantees/discount.scon
```

The faulty rule type-checks, then verification exits 1 with a [replayable counterexample](../examples/guarantees/evidence/broken.json). The [corrected rule](../examples/guarantees/evidence/discount.json) passes all six declared checks across 1,000,001 inputs. This is execution evidence for the interpreted SCON rule. It does not certify a deployed application.

The [checkout example](../examples/guarantees/checkout.scon) checks obligations across three pinned contracts. [One order](../examples/guarantees/evidence/order.json) returns HKD 90.01. Whole-domain checkout verification is [inconclusive](../examples/guarantees/evidence/checkout.json) because the order timestamp has no bounded enumeration. The [MCP adapter](../spec/language/draft-3.md#mcp-adapter-informative) exposes the same checks to agents.

## Draft 2 preview · typed contracts

The [type system](../spec/language/draft-2.md) adds Money, Decimal, Integer, DateTime, Boolean, Enum and Record. A [checkout rule](../examples/typed/checkout.scon) calls two independently versioned rules by digest. Try the example with Go 1.25 or newer.

```sh
go build -o bin/scon ./cmd/scon
(
  cd examples/typed
  ../../bin/scon typed check checkout.scon discount.scon shipping.scon
  ../../bin/scon typed eval checkout.scon order.json discount.scon shipping.scon
)
```

The checker inspects three contracts and eight examples. The member order totals HKD 90.01. The [typed MCP preview](../spec/language/draft-2.md#local-integration-informative) serves the same rule on a separate command. It leaves the five Draft 1 tools unchanged.

## Draft 1 · try it locally

Build with Go 1.25 or newer. The first build downloads the dependencies listed in go.mod. After building, these commands run offline.

```sh
go build -o bin/scon ./cmd/scon
./bin/scon validate examples/discount.scon
./bin/scon eval examples/discount.scon 10001
./bin/scon eval examples/shipping.scon 4999
```

The discount result is 9,001 cents. The trace shows that the evaluator rounded the discount down to 1,000 cents, then subtracted it from 10,001. The second example charges 500 cents for shipping and returns 5,499.

### Catch a shared defect

Suppose two applications both charged 10,000 cents at the threshold. Supply their observed outputs to the CLI.

```sh
./bin/scon compare examples/discount.scon 10000 10000 10000
```

This deliberately exits 1 with MISMATCH. The applications agree and both violate the contract. Run the same command with 9000 for both observed values to get SAMPLED_PASS. The CLI never runs the two applications. A VALID contract means its examples and declared arithmetic bounds passed validation. It cannot tell you whether the merchant approved the rule.

### Replay an exact revision

```sh
./bin/scon eval --sha256 5f89a83438372aab97a6bcf9b8e0385dc513e78d89aab635a1a8dbeb9d39b5f4 examples/discount.scon 10001
```

The digest includes all original bytes. A change as small as a final space blocks replay. The CLI exits 0 on success, 1 for a mismatch or an out-of-domain evaluation, and 2 for invalid arguments, an impossible comparison or a load failure. The table command streams every input and result in ascending order as headerless CSV.

## Connect a local MCP client

Start the executable as an MCP stdio subprocess. In a client that uses an mcpServers configuration object, replace the example paths with absolute paths to the build and the selected contracts.

```json
{
  "mcpServers": {
    "scon": {
      "command": "/absolute/path/to/bin/scon",
      "args": ["mcp", "/absolute/path/to/examples/discount.scon", "/absolute/path/to/examples/shipping.scon"]
    }
  }
}
```

Try asking an agent this question.

> List the available system contracts. Use the discount contract to explain the net price at 10,001 cents. At 10,000 cents the legacy and candidate both returned 10,000. Check whether those results satisfy the rule and include the exact contract digest.

The server exposes only files selected at launch. Restart to load edits. A client can retrieve their entire contents. Check that your client and any connected model may receive them before using private rules. See the [SCON Protocol tool reference](../spec/protocol/README.md) for all five operations.

For Draft 3, use `["typed", "mcp", "/absolute/path/to/examples/guarantees/discount.scon"]` as the argument list. Ask the agent to call `describe_typed_contract`, then use that digest for `prove_typed_contract`, [verify_stack_ir](backends/translation.md#agent-interface), and [verify_generated_implementations](backends/multilang.md#agent-interface). Review each status and compare the digests.

## Reproduce the checks

Run Go tests, then the cross-language suite with Python 3.10+, jsonschema 4.19 or later and Node.js with TypeScript support. Install Python dependencies into an environment of your choice.

```sh
go test ./...
go vet ./...
python3 -m pip install -r conformance/requirements.txt
python3 conformance/check.py
```

The suite checks positive and negative [vectors](../conformance/cases.json), compares both example domains against independent formulas, then tests all five Draft 1 tools. For Draft 2 it checks the example files against their schema and tests both typed tools against the CLI over stdio. Draft 3 adds schema validation, verification and counterexample replay through MCP. To test only the built MCP server, run `python3 tests/mcp_stdio.py ./bin/scon`. That script uses the Python standard library.

## Earlier migration prototype

The original Invariant demo checks in-memory discount examples against a YAML policy. Both simulated implementations use hardcoded pricing logic in Go. Changing the policy changes only the expected result. The prototype does not execute PHP, translate source, verify approval or certify exhaustive coverage.

### Run the demo

From the repository root with Go 1.25 or newer, run

```sh
go test ./...
go build -o ./bin/pricing-demo ./cmd/pricing-demo
./bin/pricing-demo -demo broken
./bin/pricing-demo -demo fixed -inputs examples/discount/regression.json
./bin/pricing-demo -demo shared
./bin/pricing-demo -demo truncated
```

| Demo | Expected outcome | Exit |
| --- | --- | --- |
| broken | MISMATCH at 10,000 cents. Candidate returns 10,000 and policy expects 9,000. | 1 |
| fixed | SAMPLED_PASS for the selected inputs only | 0 |
| shared | MISMATCH even though the simulated implementations agree | 1 |
| truncated | INCONCLUSIVE with the earlier failure retained on the default sample | 2 |

The CLI writes a JSON report to stdout. Invalid configuration produces an error on stderr and exits 2. Use `-contract` to select a policy and `-inputs` for an ordered JSON array of distinct integer inputs. The regression fixture stores only the input, so replay evaluates the current policy. New failures are included in the report. Automatic fixture persistence is pending.

See the [architecture proposal](history/migration-architecture.md) for planned execution and evidence handling.
