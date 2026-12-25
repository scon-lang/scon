# Invariant business rule protocol · draft 1

> **Archived draft.** See the current [SCON Specification](../../../spec/language/README.md) and [SCON Protocol](../../../spec/protocol/README.md) drafts. The original JSON example remains unchanged for historical reference.

Design proposal for review. The existing Go demo reads its own YAML format. This draft has no production interpreter or approved releases.

The portability test is whether a future team can reconstruct a historical decision using an archived contract, this specification and the original input, without access to Invariant or the application that first implemented the rule.

## Who owns what?

| Artifact | Responsibility | When it changes |
| --- | --- | --- |
| Protocol and profile | Define the file format and the exact meaning of each operation | New syntax or semantics |
| [Rule contract](discount.json) | Give a business rule a stable identity, domain, expression and examples | Business policy or reviewed content changes |
| Approval and applicability records | Establish who approved which exact bytes and when the rule applies | Approval or scheduling decision |
| Implementation binding | Map application fields, units and functions to contract inputs and outputs | Application changes |
| Evaluation and evidence | Record what was evaluated and what actually happened | Every run |

Keep approval outside the document it approves. Keep application types, source code, compiler IR, databases and transports outside the rule. A spreadsheet adapter, a service and an offline CLI can all evaluate the same contract.

## The first profile

The complete envelope is illustrated by discount.json. Every field shown is required. Objects are closed. Reject duplicate keys, extra fields, nulls, invalid UTF-8 and JSON numbers. Use UTF-8 JSON without a byte order mark. Array order matters. Object order has no semantic meaning. No imports or remote references are allowed.

- **protocol** and **profile** must match the exact identifiers in the example. An unknown identifier yields UNSUPPORTED. Never guess a compatible version.
- **rule** is a stable, owner-assigned, namespaced identifier. **revision** is a positive decimal integer string. The pair identifies one immutable publication. Reject conflicting content under the same pair.
- **description** is review text. The expression determines the result. A disagreement between prose and expression blocks human approval.
- **input** and **output** each have a nonempty name, a unit and inclusive min and max. This profile takes one nonnegative amount and returns one nonnegative amount in the same unit. Both units must be "cent". The caller binds both to the same currency with 100 cents per major unit. No currency conversion occurs. A future profile can support other scales.
- **examples** is a nonempty list of distinct in-domain input and expected output pairs. Every pair must agree with the expression. Examples document decisions at boundaries. They do not specify the behavior of unlisted inputs.

All integer values are strings of ASCII digits matching 0 or a nonzero digit followed by zero or more digits. No signs, leading zeroes, exponents, fractions or whitespace. Domain endpoints and final results are at most 9223372036854775807. Min must not exceed max. Implementations must calculate intermediates exactly or decline unsupported ranges. Never round via floating point, wrap or saturate.

### Expression grammar

Each line describes JSON values. A and B denote amount expressions, P denotes a boolean expression, N denotes a decimal literal. The bare string "input" is the only variable.

| JSON form | Type and meaning |
| --- | --- |
| "input" | Amount supplied by the caller |
| N | Constant amount in the input unit |
| ["ge", A, B] | True when A is greater than or equal to B |
| ["if", P, A, B] | Evaluate P and then only the selected amount, A for true or B for false |
| ["add", A, B] | Exact sum |
| ["sub", A, B] | Exact difference, which must be nonnegative |
| ["div_floor", A, N] | Largest integer q with q × N ≤ A, where N is a positive dimensionless constant |

The root must return an amount. Check arity and types throughout the tree, including unselected branches. No loops, implicit conversions, I/O, clocks or host-language calls. Every evaluated amount must be nonnegative and every final output must be in bounds over the entire declared domain. Establish this before accepting a contract, by enumeration or sound analysis. A known violation is INVALID_CONTRACT. If the implementation cannot establish validity, return UNSUPPORTED. Never silently narrow the domain.

For the example, 10,001 cents gives a discount of 1,000 cents and a net price of 9,001 cents. Rounding the net price down after multiplying by 90% would instead produce 9,000 cents. This is why the expression specifies where rounding occurs.

## Publication and historical replay

1. Review policy text, expression and independently supplied examples together. Record policy provenance and the reviewer's decision.
2. Archive the original contract bytes. Compute SHA-256 over those exact bytes, including whitespace and final newline. Use lowercase hexadecimal. This identifies the artifact, not the authority of its author. Verify approval through the owner's trusted review system. Never hash a reserialized copy for replay.
3. Publish an immutable approval record containing the rule, revision, digest, reviewer identity, decision, approval time and policy reference. Retain the protocol, profile and conformance examples alongside it. A correction gets a new revision.
4. Keep effective dates in a separate versioned schedule. Select by rule, explicit scope, and business event time in UTC using start-inclusive, end-exclusive intervals. Use whole-second timestamps such as 2027-01-01T00:00:00Z. Reject missing or overlapping matches. Record the exact schedule revision, event time and selected contract digest. No lookup of the current time or implicit latest version.
5. To reproduce the original decision, load the recorded digest and original inputs directly. To recompute under a retroactive correction, select from the corrected schedule and record a separate evaluation. Preserve both decisions.

For example, suppose revision 2 raises the threshold to 12,000 cents on 1 January 2027 UTC. An order of 10,000 cents one second before that date nets 9,000 cents. One at midnight nets 10,000 cents. Replaying the December order years later must still reproduce 9,000 cents. This schedule is hypothetical.

## Evaluation boundary

For a single resolved contract, the transport-independent request has exactly two fields, contract_sha256 and input. The response repeats both fields and adds status. Only OK carries an output field. Amounts use the decimal encoding above. The following exchange uses the archived example digest.

```json
{"contract_sha256":"d377393d2104aa6a0fbb89e3c8f619b42693e4378614347e23365fdbbd6a6af3","input":"10001"}
```

```json
{"contract_sha256":"d377393d2104aa6a0fbb89e3c8f619b42693e4378614347e23365fdbbd6a6af3","input":"10001","status":"OK","output":"9001"}
```

A well-formed input outside the domain returns OUT_OF_DOMAIN. A malformed request is rejected before evaluation. A missing or altered artifact returns ARTIFACT_ERROR. A malformed contract returns INVALID_CONTRACT. Unsupported profiles, operations or ranges return UNSUPPORTED. Execution failures, missing replies and timeouts are inconclusive evidence. Never replace an error with a numeric default. An OK response describes one evaluation. Comparison verdicts and release approval are separate decisions.

## Conformance before freezing version 1

- Run all examples plus 10,011 → 9,010, both domain endpoints and 1,000,001 → OUT_OF_DOMAIN.
- Reject "010000", 10000 as a JSON number, a zero divisor, a boolean result, duplicate keys, inconsistent examples and a reachable negative amount.
- Check exact arithmetic with a separate identity rule at 9007199254740993, beyond the consecutive integer range of binary64.
- Change one byte in a pinned artifact and expect ARTIFACT_ERROR. Exercise the effective-date boundary and historical replay above.
- Build two independent readers in different languages. Compare all 1,000,001 discount outputs. Then model a second real business rule before standardizing the operator set.

This profile intentionally covers a narrow class of pure pricing decisions. Future profiles can add records, dates, currencies and decision tables. Preserve old definitions and test vectors indefinitely. No future engine is required to support every profile, but it must identify unsupported contracts explicitly.
