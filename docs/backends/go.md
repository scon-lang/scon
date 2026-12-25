# Go generation and bounded execution checks

The [Go backend](../../internal/gogen) translates a standalone [Draft 3](../../spec/language/draft-3.md) numeric rule through the [stack IR](translation.md) into a single Go file. The package has no imports. Use a separate directory for each generated rule. To run this function alongside Python and TypeScript, see [cross-language verification](multilang.md).

## Try the discount rule

Build from the repository root with Go 1.25 or later. These commands create a new package directory, generate source there, compile it and check a fresh generation against the interpreter.

```sh
go build -o bin/scon ./cmd/scon
root=examples/guarantees
rule="$root/discount.scon"
mkdir -p generated/discount
./bin/scon generate "$rule" --target go > generated/discount/rule.go
go test ./generated/discount
./bin/scon verify-go "$rule"
```

The file declares package `rule`. An application can alias the import to its business name. The following example uses the generated discount package in this module.

```go
package main

import (
    "fmt"
    discount "github.com/scon-lang/scon/generated/discount"
)

func main() {
    d := discount.Evaluate(10000)
    if d.Status != "OK" {
        fmt.Println(d.Status, d.FailedCheck)
        return
    }
    fmt.Println(*d.Output) // 9000
}
```

The function uses exact int64 coefficients. For this contract the input and output currency are HKD and both scales are 2. The caller must check these units before calling the function. Read `InputKind`, `InputCurrency`, `InputScale` and the corresponding output constants in the generated source. No currency conversion occurs.

| Status | Meaning | Output |
| --- | --- | --- |
| OK | Every required check passed | Pointer to the amount, including zero |
| OUT_OF_DOMAIN | The coefficient is outside the inclusive input bounds | nil |
| PRECONDITION_FAILED | A named requirement failed before calculation | nil |
| GUARANTEE_VIOLATION | A postcondition or invariant failed | nil |

The last two results include the first failing `phase.name` in `FailedCheck`. A caller should never substitute zero for a missing output.

## Which IR is used?

Both `generate ROOT --target go` and `verify-go ROOT` accept `--sha256 DIGEST` for the contract and one of the following choices.

| Option | Behavior |
| --- | --- |
| Neither | Compile the validated contract in memory. Requires no Lean installation. |
| `--ir PROGRAM.json` | Validate the supplied bytes and require the same decoded program as a fresh compilation. Reformatting changes the recorded IR digest. This check runs in Go. |
| `--bundle DIR` | Replay the [Lean translation check](translation.md), compare the regenerated evidence with the bundle and require ALL_CHECKED before using its IR. The Go backend also requires an exact decoded match with its compiler. |

Use the bundled translation example with the [pinned Lean toolchain](../../lean-toolchain). For different Lean builds, generate a fresh translation bundle in a new directory.

```sh
./bin/scon generate "$rule" --target go --bundle "$root/translations/discount"
./bin/scon verify-go "$rule" --bundle "$root/translations/discount"
```

The [emitter](../../internal/gogen/emit.go) reconstructs expressions from validated instructions using Go syntax trees and formats the resulting file with go/format. Check ordering and type information come from the program. The loader has already checked addition and subtraction ranges. Nested selections involve only pure, total expressions. A fixed currency comparison may reduce to a constant.

Discounts deserve special care. Multiplying an int64 price by the rate numerator can overflow even when the final price fits. For price p, rate n/d and nonnegative integer division, the generated helper computes the discount as `(p / d) * n + ((p % d) * n) / d`. The first product is at most p. The remainder product is below 10¹⁸ because 0 ≤ n ≤ d ≤ 10⁹. The resulting discount is at most p. The test suite compares the implementation against the interpreter's wide arithmetic up to the maximum int64 input.

## Evidence from the local build

| Generated file | Execution evidence | Result |
| --- | --- | --- |
| [Discount](../../examples/guarantees/go/discount/rule.go) | [1,000,001 decisions](../../examples/guarantees/go/discount/report.json) | EXHAUSTIVE_PASS |
| [Shipping](../../examples/guarantees/go/shipping/rule.go) | [1,000,001 decisions](../../examples/guarantees/go/shipping/report.json) | EXHAUSTIVE_PASS |
| [Faulty discount](../../examples/guarantees/go/broken/rule.go) | [1,000,001 matching decisions, one violation](../../examples/guarantees/go/broken/report.json) | MISMATCH |

Run `./bin/scon verify-go examples/guarantees/broken.scon` to reproduce the shared failure. The command intentionally exits 1. At 10000 the rule starts discounting one cent too late. Both sides withhold the amount and report `ensures.threshold_price`.

A separate [regression test](../../internal/gogen/verify_test.go) changes only the generated threshold comparison from `>=` to `>`. This time the SCON interpreter returns 9000 and the changed Go function rejects the transaction. The test checks that the runner reports exactly one differing decision. The [independent formula tests](../../internal/gogen/generate_test.go) also exercise both checked-in Go packages across their entire domains.

The [shared runner](../../internal/worker/verify.go) compiles a fresh copy of the source and a fixed [driver](../../internal/worker/drivers/go.go.txt) in a temporary module. It disables workspace lookup, cgo, automatic toolchain downloads and the module proxy. The worker receives a minimal environment. The temporary files are removed after execution. Go may retain build artifacts in the local build cache. Use a trusted local toolchain and host. The temporary directory provides no OS-level sandbox.

The checker accepts no user-supplied Go source or executable. To connect a file under review with a report, compare the SHA-256 of its exact bytes against `source_sha256`. Check the contract and IR digests too. The report identifies the generator, driver, build toolchain and comparison executable. A new Go version or platform can change the source formatting or compiled hash.

Each row must correspond to the next input in the interpreted domain. The comparison checks status, optional output and failed property. The runner continues after a mismatch and records the first disagreement, preferring it over a shared policy failure.

* **EXHAUSTIVE_PASS** requires every planned decision to match, at least one accepted input and no SCON guarantee violation. Matching requirement exclusions count as checked and are reported separately.
* **MISMATCH** blocks on a different decision or a shared guarantee violation.
* **INCONCLUSIVE** blocks on incomplete or out-of-order results, a failed build or worker, cancellation, a 90-second timeout or an excessive domain. The interpreter limits execution to 1,000,001 inputs and 64,000,000 expanded expression nodes across those inputs. There is no sampling fallback.

The CLI returns 0 for successful generation or an exhaustive pass, 1 for blocking results and 2 for argument, load, artifact or generation errors. The optional bundle replay uses the translation checker's own deadline. Only the Lean model of the stack program has a translation theorem. The build comparison covers the recorded driver and generated function on their finite domain. It leaves edited files, PHP implementations, deployment bindings and independent business approval outside its scope.

## Agent interface

Start `./bin/scon typed mcp examples/guarantees/discount.scon`. Use `describe_typed_contract` to obtain the pinned digest. Both tools take only `contract_sha256`.

* `generate_go_implementation` returns source, generator ID and exact contract, IR and source digests.
* `verify_generated_go` compiles a fresh generation locally and returns the bounded execution report.

Compare both sets of digests. For proof evidence, also call `prove_typed_contract` and `verify_stack_ir`. Clients cannot supply code, paths, flags or shell commands through these tools.
