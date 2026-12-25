# SCON Specification · draft 1

**Status** — Working draft. The first profile covers deterministic integer pricing. Any runtime can read a SCON file without an agent, a network or the [SCON Protocol](../protocol/README.md).

A SCON document specifies a total function on a finite input domain. Given the same bytes and in-domain input, every conforming evaluator must return the same integer. Conformance does not determine which policy applies to a customer. The rule owner decides that separately.

For currency-aware inputs, dates and cross-contract calls, see the [Draft 2 type system](draft-2.md). For executable requirements, postconditions and invariants, see [Draft 3 guarantees](draft-3.md).

Standalone numeric Draft 3 rules support [Lean policy checks](../../docs/backends/lean4.md), [verification of the compiled stack program](../../docs/backends/translation.md) and [Go, TypeScript and Python execution checks](../../docs/backends/multilang.md).

## Review a rule

Read the [discount contract](../../examples/discount.scon). Below 10,000 cents the merchant charges the full subtotal. At the threshold and above, the merchant subtracts ten percent rounded down to a whole cent.

| Subtotal | Discount | Net price | What it checks |
| ---: | ---: | ---: | --- |
| 9,999 | 0 | 9,999 | Just below threshold |
| 10,000 | 1,000 | 9,000 | Threshold included |
| 10,001 | 1,000 | 9,001 | Round the discount down before subtracting |
| 10,010 | 1,001 | 9,009 | Next discount increment |

The rounding order matters. At 10,001 cents, taking 90% and rounding down gives 9,000, one cent below the agreed result. The [shipping contract](../../examples/shipping.scon) exercises a different policy using the same language.

## Document format

The [JSON Schema](../schemas/scon-draft-1.schema.json) checks the structural subset. The following requirements also apply to the original bytes and to evaluation.

- Use one UTF-8 JSON object without a BOM. Only objects, arrays and strings are allowed. Reject invalid Unicode, unpaired surrogates and U+FFFD. Object keys must be unique after JSON escape decoding and are case sensitive. All listed fields are required. Reject unknown fields at every level. Object key order has no semantic meaning.
- Use canonical decimal strings matching the entire pattern `0|[1-9][0-9]*`. Every serialized number is in 0 through 9223372036854775807. No sign, leading zeroes, whitespace, fractions, exponents or JSON numbers. This also applies to callers transmitting amounts.
- Set **specification** to `scon/draft-1` and **profile** to `integer-pricing/1`. Version selection is exact.
- **rule** is an owner-scoped identifier of up to 128 ASCII characters matching `[a-z][a-z0-9.-]*/[a-z][a-z0-9_-]*`. **revision** is a positive decimal string. Distinct artifacts claiming the same rule and revision conflict. Owners must coordinate namespaces and publication outside this draft.
- **description** is nonempty review text. It cannot alter execution. A reviewer should resolve any disagreement between the description, examples, expression and source policy before approving the rule.
- **input** and **output** each contain **name**, **unit**, **min** and **max**. Names match `[a-z][a-z0-9_]*`. Both units must be `cent`. The caller binds both amounts to one currency with 100 cents per major unit. There is no conversion. Bounds are inclusive and ordered.
- **expression** is an amount according to the grammar below.
- **examples** is a nonempty array of objects with **input** and **expected**. Inputs must be distinct and in domain. Expected values must match evaluation.

## Expressions

In this table A and B denote amount expressions, P denotes a predicate and N denotes a literal decimal string. Operations use fixed-length JSON arrays.

| Form | Result | Semantics |
| --- | --- | --- |
| `"input"` | Amount | The supplied integer |
| N | Amount | Constant in cents |
| `["ge", A, B]` | Predicate | A ≥ B |
| `["if", P, A, B]` | Amount | Evaluate P, then A if true or B if false |
| `["add", A, B]` | Amount | Exact A + B |
| `["sub", A, B]` | Amount | Exact A − B, which must be nonnegative |
| `["div_floor", A, N]` | Amount | Largest integer q satisfying q × N ≤ A. N is a positive, dimensionless constant. |

Check types, arity and divisors on every branch. Evaluate operands left to right. Evaluate only the selected branch of an if. Use exact integers for intermediate arithmetic, even when a temporary sum exceeds the maximum serialized integer. No rounding except div_floor. No implicit coercion, I/O, imports, clock access or host callbacks.

## Validation and execution

1. Check the encoding, structure, version, profile, types and literal ranges.
2. Verify each example and establish for every declared input that all evaluated amounts are nonnegative and the final result lies inside the output bounds. Enumeration or sound analysis may establish these conditions. Partial coverage cannot yield VALID.
3. Reject violations with INVALID_CONTRACT. Report UNSUPPORTED for unknown versions, operations and unsupported resource requirements. If a check cannot be completed, never substitute a value or silently reduce the domain.
4. For a validated contract, reject malformed requests with INVALID_REQUEST. Return OUT_OF_DOMAIN for an otherwise valid amount outside its domain. Only an OK evaluation has an output.

The Go reader accepts files up to 65,536 bytes, at most 64 nested containers, at most 1,000,001 inputs, and at most 32,000,000 expression nodes times inputs. Every operator, input reference and literal counts once. These are implementation limits. It enumerates the domain before serving any results.

## Identity and historical replay

Compute a lowercase SHA-256 digest over the exact file bytes including whitespace and final newline. Preserve those bytes. Never reserialize a file to reconstruct its digest. An editor changing line endings creates a different artifact.

Keep a separate immutable approval record for the digest, rule, revision, owner decision, timestamp and policy reference. Record the binding from application fields to SCON names and units. A digest identifies bytes. It cannot establish approval or the correctness of a binding.

For time-dependent policies, record the scope, business event time, schedule revision, selected digest, original input and result. Use half-open UTC intervals and reject ambiguous or missing selections. Replay by recorded digest. Record retrospective corrections as separate evaluations. Archive this specification, its schema, test cases and evaluator builds alongside published artifacts. This prototype implements digest checks. Approval and scheduling are design guidance for future services.

## Conformance (informative)

Run `python3 conformance/check.py` from the repository root. The independent Python fixture reader uses the schema and exact Python integers. The Go reader parses directly. The test compares every input and output with a third, hand-written formula for each example. See [test vectors](../../conformance/cases.json) for edge cases. The original [Invariant draft](../../docs/history/invariant-draft-1/README.md) is preserved as design history and has a different identifier and digest.
