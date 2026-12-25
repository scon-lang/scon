# Existing architecture audit

**Observed at Git revision `cb855f8`.** This assessment separates text in the [authoritative drafts](../../SPECIFICATION.md), inspected code, saved reports and local observations. Proposed changes appear in the [review](../../proposals/0002-language-foundation.md). No existing format has been retired.

## What is inside a file?

SCON already has a domain-specific language. Its concrete syntax is a restricted JSON encoding of a custom, versioned contract model. A document is an instance. The separate JSON Schemas describe structural restrictions. Neither JSON syntax nor schema validation determines what a call returns.

The tracked corpus contains 18 `.scon` paths, 10 distinct byte sequences. Two paths select [Draft 1](../../spec/language/README.md), three [Draft 2](../../spec/language/draft-2.md) and thirteen [Draft 3](../../spec/language/draft-3.md), including eight proof and translation snapshots. This count comes from enumerating `git ls-files '*.scon'`, reading the specification field and grouping identical bytes. It measures repository coverage only.

| Layer | Evidence and consequence |
| --- | --- |
| Encoding | [Decode and Object](../../internal/sconjson/json.go) read UTF-8 tokens, reject duplicate keys after unescaping, replacement characters, numbers, nulls and trailing data. Booleans are enabled for typed documents. Closed field sets are checked before ordinary struct binding. A map-only decoder could already have lost evidence of duplicates. |
| Structure | [Draft 1](../../spec/schemas/scon-draft-1.schema.json), [Draft 2](../../spec/schemas/scon-draft-2.schema.json) and [Draft 3](../../spec/schemas/scon-draft-3.schema.json) constrain fields and value shapes. The Draft 3 schema itself calls out additional semantic checks. A syntactically valid SHA-256 string need not identify a supplied dependency. |
| Identity | Rule, revision, exact specification and profile select meaning. SHA-256 identifies the original bytes, including the final newline. Two reserializations may have the same behavior and different identities. [Typed graph resolution](../../internal/typed/contract.go) checks supplied snapshots, pins, conflicts, cycles, mixed drafts, duplicates and unused files. |
| History | [Migration notes](../migration.md) and [Convert](../../internal/migrate/convert.go) describe the BCS-to-SCON identifier and pin rewrite. It still emits JSON. BCP names changed on the protocol side. The [Invariant archive](../history/invariant-draft-1/README.md) and [YAML prototype](../../internal/contract/contract.go) have separate histories and contracts. |

## From expressions to decisions

**Draft 1, `scon/draft-1` with `integer-pricing/1`.** In the [discount](../../examples/discount.scon), `["ge","input","10000"]` tests the input in cents. Strings encode canonical nonnegative integers, input references and operator names. Arrays encode prefix operations with fixed arity. [parse and eval](../../internal/scalar/expression.go) build a recursive tree, distinguish amounts from `ge` predicates, require a positive literal divisor, check both branches and execute only the selected branch. Exact intermediate sums may exceed the serialized ceiling of 2⁶³−1. A reached negative subtraction invalidates the rule. [Load](../../internal/scalar/contract.go) runs examples and enumerates the closed domain to check intermediate safety and output bounds. The draft also allows sound analysis. At 10,001 cents the rule subtracts 1,000, giving 9,001. Flooring 90% of the input would give 9,000.

**Draft 2, `scon/draft-2` with `typed-pricing/1`.** [Checkout](../../examples/typed/checkout.scon) takes a record and calls pinned rules. [Types](../../internal/typed/types.go) encode inclusive bounds, fixed scales 0–9, currency tags, UTC seconds, Boolean, named enums and exact records. Numeric coefficients lie in [0, 2⁶³−1]. [compile, operation and discount](../../internal/typed/expression.go) produce a typed result and a Go closure over a call frame. They check arity, scope, tags, interval joins, both branches and argument containment. No branch narrowing occurs. For input [0,10], `input − input` yields interval [−10,10] and is rejected. Draft 1 can establish safety by evaluation. Preserve this difference.

Calls bind a resolved child at check time. Operands run left to right, fields in ASCII order, `and` short-circuits and `if` selects one branch. Money discount computes `x − floor(x × r / 10^s)` on coefficients with a wide product. [Load and resolve](../../internal/typed/contract.go) check every unique contract's examples, even when a root example never visits a child. `TYPECHECKED` covers these checks, with no whole-domain guarantee.

**Draft 3, `scon/draft-3` with `typed-pricing/1`.** The [guarantees implementation](../../internal/typed/guarantees.go) attaches uniquely named Boolean clauses. Requirements see input. Postconditions and invariants also see output. Predicates cannot call other contracts. At least one postcondition or invariant is required. The invocation order is requirements, body with reached child calls, postconditions, then invariants. Within each phase the first failed ASCII-sorted name wins. A root requirement failure excludes the input. A reached child requirement failure violates the caller's obligation. Failed checks withhold the root output. Diagnostic observations are separate.

Each file describes one rule. The maps in [the batch example](../../examples/systems/batch-limit.scon) constrain a single decision, including `no_invented_tasks`. No feature declarations, persistent state, initial states, transition relation, separate environmental assumption clause or temporal invariant exist here. Caller requirements serve as premises. Currency binding, authority and environment can remain external assumptions. [SIP 0001](../../proposals/0001-system-model.md) discusses possible extensions.

## Three distinct representations

| Representation | Consumer and boundary |
| --- | --- |
| JSON source | Source of record used by readers, graph pins, [local catalog](../../internal/protocol/catalog.go) and [MCP wiring](../../cmd/scon/mcp.go). [Protocol Draft 1](../../spec/protocol/README.md) covers the local scalar catalog. Typed tools are previews. |
| Reader-specific executable forms | Draft 1's tree and Draft 2/3's `expr{result, run}` closures suit interpretation. A closure loses the inspectable operator tree needed for a portable semantic IR. |
| [`scon-stack/1`](../backends/translation.md) | Specialized postfix code for standalone numeric Draft 3. [read and Compile](../../internal/stackir/compile.go) unmarshal the validated source again. [Validate](../../internal/stackir/validate.go) checks digest, ports, instruction restrictions, stack types and ordered check IDs. Validation alone cannot detect a well-typed changed threshold. |

The [actual discount program](../../examples/guarantees/translations/discount/program.ir.json) emits `input push:10000 ge` and a discount branch with `dup push:10 mul push:100 div sub`. A `select` consumes both alternatives. Each property has separate code. The scalar model can calculate all results eagerly because these operations are pure and total. This preserves the modeled decision while leaving the interpreter's short-circuit trace and cost outside the claim. Extending this strategy to a potentially failing child call would change observable behavior.

## Evidence paths and their limits

1. [Verify](../../internal/typed/verify.go) enumerates the interpreted root domain in the draft order, counts root exclusions and reached checks, stops at the first violation and requires a completed admissible case. DateTime, oversized products, work limits, cancellation or no admissions can leave the result inconclusive. A child may have zero coverage.
2. [Lean policy generation](../../internal/lean4/generate.go) independently rereads the validated JSON, maps numeric coefficients to Lean `Int`, defines `admitted` from bounds and requirements, and emits a first-example witness, an output-range goal and one goal per postcondition and invariant. Examples supply no assumed expected values. Tactics include simplification, case splitting and `omega`. [The checker](../../internal/lean4/check.go) uses [Lean 4.19.0](../../lean-toolchain), regenerated source, a required witness, a clean final run and per-theorem axiom reports restricted to `propext`, `Quot.sound` and `Classical.choice`. A successful subset is rechecked separately. Generating a goal establishes nothing about its truth.
3. [Translation.lean](../../internal/lean4/Translation.lean) defines a typed scalar source, evaluation, stack machine and independent compiler. `compile_correct` preserves the underlying stack with any continuation. `rule_correct` preserves the body and ordered truth vector. `decision_correct` accounts for bounds and first failure. [Artifact checks](../../internal/lean4/translation.go) embed source and IR as data, compare the candidate with the reference lowering and derive decision equivalence over integer coefficients. Structural difference alone leaves behavioral difference open. A separate witness can establish differing decisions.
4. [Generation](../../internal/multilang/generate.go) and [workers](../../internal/worker/verify.go) compare Go, Python and TypeScript with [ScalarCases](../../internal/typed/scalar.go), including presence of output and first failed property. A shared guarantee violation blocks success even if every worker agrees. The reported builds and finite domain delimit the claim.

Both Lean paths have a restricted standalone numeric subset. Records, composed checkout and general state transitions are outside it. The [independent price theorem](../../conformance/discount_policy.lean) checks an alternative formula over an independently specified range. It can catch a mistake repeated in the generated admission predicate.

## Observations and controls

Local read-only `typed check` and `typed verify` runs used the existing CLI on the five roots below. All five passed static and example checks. The four merchant verification results matched the saved JSON as parsed data. No Lean or generated-runtime replay was performed for this review.

| Root | Interpreter outcome | What distinguishes it |
| --- | --- | --- |
| [Batch limit](../../examples/systems/batch-limit.scon) | EXHAUSTIVE_PASS, 4,097 completed | Three checks on each input. No claim about queue updates. |
| [Discount](../../examples/guarantees/evidence/discount.json) | EXHAUSTIVE_PASS, 1,000,001 completed | [Saved policy report](../../examples/guarantees/proofs/discount/report.json) records 7 of 7 proved. |
| [Shipping](../../examples/guarantees/evidence/shipping.json) | EXHAUSTIVE_PASS, 1,000,001 completed | [Saved policy report](../../examples/guarantees/proofs/shipping/report.json) records 4 of 4 proved. |
| [Broken](../../examples/guarantees/evidence/broken.json) | MISMATCH on visit 10,001, HKD 100.00 | [Policy](../../examples/guarantees/proofs/broken/report.json) records 5 of 7 proved. [Translation](../../examples/guarantees/translations/broken/report.json) records ALL_CHECKED. [Workers](../../examples/guarantees/evidence/multilang/broken.json) record MISMATCH. |
| [Checkout](../../examples/guarantees/evidence/checkout.json) | INCONCLUSIVE, zero visits | DateTime enumeration unavailable. One [successful order](../../examples/guarantees/evidence/order.json) cannot close the gap. |

The saved [changed calculation](../../examples/guarantees/translations/changed-threshold/report.json) and [changed predicate](../../examples/guarantees/translations/changed-check/report.json) both record IR_MISMATCH with witnesses. They test different failures. Preserve both.

## Where the definition ends

The drafts prescribe encoding, operator meaning, ordering, types, ranges, snapshot identity and observable decisions in prose, tables and formulas. Draft 3 specifies enumeration order and cutoffs for its preview. The executable readers choose data structures, error text, resource accounting and implementation strategies. For example, the Go scalar loader uses a 32,000,000 node-input budget. Draft 2 describes its Go preview's 32-file ceiling. Diagnostics for several simultaneous malformed declarations should not be inferred from incidental Go map iteration.

Only selected decoded models have mechanized definitions and proofs. Correspondence from original bytes through Go parsing and typing to those models remains trusted. [Python conformance](../../conformance/check.py) has an independent Draft 1 reader and selected typed checks. [MCP tests](../../tests/mcp_stdio.py) check integration. Neither supplies a second full typed semantics. The [migration plan for two frontends](FRONTEND_MIGRATION.md) identifies reuse boundaries and the evidence needed to cross them.
