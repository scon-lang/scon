# SCON Specification · Draft 3 guarantees

**Status** — Executable preview. This draft adds named requirements, postconditions and invariants to the [Draft 2 type system](draft-2.md). The Go interpreter checks them on individual calls and can enumerate bounded root domains. The resulting evidence concerns the supplied SCON files and their interpreted behavior. External implementations and deployed services require independent checks.

## A failure that the examples miss

The [faulty rule](../../examples/guarantees/broken.scon) and [corrected rule](../../examples/guarantees/discount.scon) both pass their examples at HKD 99.99 and HKD 100.01. Their behavior at HKD 100.00 differs. The named postcondition `threshold_price` requires a net price of HKD 90.00 at that input. The faulty rule starts discounting one cent late and charges HKD 100.00.

| Run | Result | Evidence |
| --- | --- | --- |
| [Faulty discount](../../examples/guarantees/evidence/broken.json) | MISMATCH | First counterexample on input 10,001 in ascending order, including zero |
| [Corrected discount](../../examples/guarantees/evidence/discount.json) | EXHAUSTIVE_PASS | Six clauses checked across 1,000,001 subtotals |
| [Shipping](../../examples/guarantees/evidence/shipping.json) | EXHAUSTIVE_PASS | Two clauses checked across 1,000,001 subtotals |
| [One member order](../../examples/guarantees/evidence/order.json) | OK | Twelve checks across three contracts. Payable amount HKD 90.01 |
| [Entire checkout domain](../../examples/guarantees/evidence/checkout.json) | INCONCLUSIVE | No bounded DateTime enumeration. No inputs visited. |

These snapshots illustrate the current interpreter. They record hashes of the contract files. For a release decision also retain the evaluator build, environment and independent policy approval.

## Declare guarantees

Set `specification` to `scon/draft-3` and `profile` to `typed-pricing/1` throughout a graph. Retain all Draft 2 fields and add one `guarantees` object with three required maps. An empty map is allowed, but at least one postcondition or invariant must be present. Use unique property names matching `[a-z][a-z0-9_]*` across all three maps within each contract.

The following fragment applies to a rule that takes a Money value and returns a Money value. The full [discount file](../../examples/guarantees/discount.scon) includes two additional threshold checks.

```json
{
  "guarantees": {
    "requires": {
      "nonnegative_subtotal": ["ge", "input", ["money", "HKD", "0.00"]]
    },
    "ensures": {
      "net_nonnegative": ["ge", "output", ["money", "HKD", "0.00"]],
      "no_increase": ["ge", "input", "output"]
    },
    "invariants": {
      "currency_preserved": ["same_currency", "input", "output"]
    }
  }
}
```

| Map | Available values | Responsibility |
| --- | --- | --- |
| `requires` | input | The caller must meet these conditions before execution. |
| `ensures` | input and output | The callee must return a value satisfying these conditions. |
| `invariants` | input and output | A property of the business data must survive this transformation, for example currency identity. |

An invariant describes a relationship at the boundary of one pure call. It is evaluated after the postconditions. It makes no claim about intermediate machine states, earlier orders or future rule revisions. The rule owner must carry the desired invariant forward and recheck it after changes.

The [checkout example](../../examples/guarantees/checkout.scon) introduces an illustrative minimum subtotal of HKD 0.01. It calls a fixed 10% discount rule and a separate shipping rule. Only member pricing guarantees that the net price never exceeds the subtotal. Checkout permits a delivery charge up to HKD 5.00 and forbids a surcharge on pickup.

## Predicate semantics

Every property must have Boolean type. Use the existing expression grammar except that predicates cannot call other contracts. Passing predicates cannot relax the type or range rules of the executable body. Check all branches, including those never selected in examples. The [schema](../schemas/scon-draft-3.schema.json) handles structure. The compiler checks types, scope, name uniqueness and operator arity.

The following forms are reserved for predicates.

| Form | Meaning |
| --- | --- |
| `"output"` | Current invocation's result. Illegal in the executable body and in requirements. |
| `["eq", A, B]` | Exact equality of compatible types. Record equality is structural. Numeric kinds, scales and currency must match. |
| `["not", P]` | Negation of a Boolean predicate. |
| `["same_currency", A, B]` | Both operands must be Money. Compare only their currency codes. The codes are fixed by their types. |

Use `["if", P, Q, true]` to express “whenever P holds, Q must hold”. The predicate counts as checked when P is false. A passing count does not tell a reviewer how often Q actually ran. Keep independent boundary examples and inspect the conditions themselves. For instance, the discount clauses exercise the threshold and direction of the price change. They leave many individual prices unspecified.

## Invocation and composition

1. Verify the root and every pinned import using the [Draft 2 snapshot rules](draft-2.md#contract-composition-and-replay). Reject mixed drafts. Each example must meet its requirements, complete all reached checks, and match its expected output. A failed example prevents loading the graph.
2. Decode and validate the typed input. Malformed requests fail before execution. An amount outside its type bounds returns OUT_OF_DOMAIN.
3. Check requirements in ascending ASCII property name order. A false root requirement returns PRECONDITION_FAILED without running the body. A false requirement in a dependency means the calling rule supplied an invalid argument and therefore violates a guarantee.
4. Evaluate the body. Each called contract repeats this protocol with its own input and output. Skip unselected branches. Abandon the complete evaluation at the first failed check. Never substitute a zero, false or missing value to continue the calculation.
5. Check postconditions, then invariants, each in ascending ASCII name order. Return OK with output only after success. A failed postcondition, invariant or dependency obligation returns GUARANTEE_VIOLATION and withholds the root output.

Each executed check identifies the rule, exact SHA-256 digest, phase, name and result. A failure also records the local input and, if available, the observed result for diagnosis. Do not treat the observed value as a successful decision. Logs can contain business data.

## Evidence scope

For root input domain D and root requirements R, execution must succeed for every x in D for which R(x) holds. In particular, every reached child requirement must hold. The following results answer different review questions.

| Result | Scope |
| --- | --- |
| TYPECHECKED | The graph passed static checks and included examples. |
| OK | One admissible input completed every reached check. |
| MISMATCH | The verifier found a concrete violation and stopped. Replay the supplied root input against the same digest. |
| INCONCLUSIVE | Enumeration was unavailable, exceeded a budget, was cancelled or admitted no inputs. |
| EXHAUSTIVE_PASS | Every declared root input was visited, at least one was admissible, and all admissible calls completed their reached checks. |

The verifier walks numeric coefficients in ascending order, Booleans false then true, and enum members in ASCII order. It enumerates the Cartesian product of record fields in ascending field name order, last field varying fastest. DateTime, more than 1,000,001 root inputs or more than 64,000,000 expanded expression nodes times inputs yield INCONCLUSIVE. The Draft 2 limit of 10,000 nodes per expanded rule includes all predicates. The verifier does not silently sample.

Reports include planned size when known, visited inputs, root exclusions, successful completions and per-property invocation and failure counts. A failed root requirement contributes to exclusions. A child failure always blocks the parent. An uncalled rule can have zero coverage, and a rule called twice can have two checks per input. Exhaustive coverage of the root does not establish independent coverage of all possible child inputs. Enumeration never emits PROVED. The separate [Lean 4 backend](../../docs/backends/lean4.md) checks named theorems about generated models.

## Run and replay (informative)

Build with `go build -o bin/scon ./cmd/scon` from the project root. Then run the following from the example directory.

```sh
cd examples/guarantees
../../bin/scon typed check broken.scon
../../bin/scon typed verify broken.scon
../../bin/scon typed eval --sha256 a8953d27d9153b4706964616f7f630dff8ae2c31b4376fa74e025e4fa8f5769a broken.scon boundary.json
../../bin/scon typed verify discount.scon
../../bin/scon typed verify shipping.scon
../../bin/scon typed eval checkout.scon order.json discount.scon shipping.scon
../../bin/scon typed verify checkout.scon discount.scon shipping.scon
```

The two faulty executions and the incomplete checkout verification intentionally exit 1. A successful check, evaluation or exhaustive run exits 0. Invalid arguments, malformed inputs and load failures exit 2. For a new counterexample, serialize `counterexample.root_input` alone as the input file and supply the reported root digest plus the original dependency snapshots.

## MCP adapter (informative)

Run `scon typed mcp ROOT [DEP ...]` as an MCP stdio subprocess. Use `describe_typed_contract` to retrieve the source and digest, then call `verify_typed_contract` with the single argument `contract_sha256`. This tool is available only for a Draft 3 root. It returns the CLI verification report. For replay, pass the root digest and the JSON-encoded counterexample input to `evaluate_typed_contract`. Check the decision status as well as transport success. A successful tool invocation can return MISMATCH or INCONCLUSIVE.

For symbolic proof attempts, Draft 3 also exposes [generate_lean_definition and prove_typed_contract](../../docs/backends/lean4.md#agent-interface-and-tests) for the selected digest.

For translation checks on standalone numeric contracts, see [generate_stack_ir and verify_stack_ir](../../docs/backends/translation.md#agent-interface).
