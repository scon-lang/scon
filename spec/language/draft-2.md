# SCON Specification · Draft 2 type system

**Status** — Experimental. The `typed-pricing/1` profile defines the input and output of a rule, the operations allowed on each type, and how one rule can safely call another. [Draft 1](README.md) remains available for single integer pricing functions. Neither reader upgrades files implicitly.

## One decision, three contracts

For an illustrative Hong Kong merchant, a member places a HKD 100.01 order. At 00:00:00 UTC on 1 January 2027 the member discount takes effect. Replay uses the order time passed by the caller. Running the same file and input next year gives the same result.

```mermaid
flowchart LR
  A[Order record] --> B[Checkout]
  B -->|Eligible member| C[Member price]
  B -->|Guest or before start| D[Original subtotal]
  B -->|Delivery| E[Shipping fee on subtotal]
  B -->|Pickup| F[Zero fee]
  C --> G[Add HKD amounts]
  D --> G
  E --> G
  F --> G
  G --> H[Total in HKD]
```

| Subtotal | Tier | Ordered at UTC | Fulfilment | Payable | Reason |
| ---: | --- | --- | --- | ---: | --- |
| 100.01 | member | 2026-12-31 23:59:59 | delivery | 100.01 | Offer has yet to start |
| 100.01 | member | 2027-01-01 00:00:00 | delivery | 90.01 | Discount of 10.001 rounds down to 10.00 |
| 100.01 | guest | 2027-01-01 00:00:00 | delivery | 100.01 | Member price does not apply |
| 49.99 | member | 2027-01-01 00:00:00 | delivery | 54.99 | Delivery costs 5.00 |
| 49.99 | member | 2027-01-01 00:00:00 | pickup | 49.99 | No delivery fee |

Inspect the [checkout](../../examples/typed/checkout.scon), [member price](../../examples/typed/discount.scon), [shipping](../../examples/typed/shipping.scon) and [input](../../examples/typed/order.json) together. Checkout owns eligibility. The member price rule owns the threshold and rounding. The shipping rule uses the original subtotal.

## File and value model

Use one UTF-8 JSON object with the [Draft 2 schema](../schemas/scon-draft-2.schema.json). The schema checks structure. The semantic checks below are mandatory, including validation before duplicate keys could be overwritten. All object fields are required unless stated otherwise. Reject extra keys, keys that become duplicates after escape decoding, nulls, JSON numbers, malformed Unicode, U+FFFD, BOMs and trailing documents. Object order is irrelevant. Names and codes are case sensitive.

Use `"specification": "scon/draft-2"` and `"profile": "typed-pricing/1"`. Preserve the [Draft 1 rule identifier, revision, description and byte identity conventions](README.md#document-format). Each file also contains an imports object, one input type, one output type, one expression and a nonempty array of distinct example inputs paired with expected outputs. The caller must pass one complete value. There are no missing-value defaults or implicit conversions.

| Type | Declaration fields beyond `type` | Example wire value | Meaning |
| --- | --- | --- | --- |
| Integer | min, max | `"12"` | Bounded nonnegative whole number |
| Decimal | scale, min, max | `"0.10"` | Fixed-scale quantity. A rate of 0.10 represents ten percent. |
| Money | currency, scale, min, max | `{"currency":"HKD","amount":"100.01"}` | Amount in major units of the specified currency |
| DateTime | None | `"2027-01-01T00:00:00Z"` | UTC instant with whole-second precision |
| Boolean | None | `false` | JSON boolean. The string `"false"` is invalid. |
| Enum | name, members | `"member"` | One symbol from a named, closed set |
| Record | fields | `{"pickup":true}` | Exact set of named, typed fields. Nesting is allowed. |

A complete Money type looks like this.

```json
{"type":"Money","currency":"HKD","scale":"2","min":"0.00","max":"10000.00"}
```

### Exact numbers and currency

- Scale is a single digit string from `"0"` through `"9"`. Integer has implicit scale zero. Write the whole part as `0` or a nonzero digit followed by ASCII digits. For scale s greater than zero append a decimal point and exactly s digits. For scale zero omit the point. Reject signs, exponents, whitespace, leading zeroes and extra precision.
- Remove the point to obtain a nonnegative integer coefficient no greater than 9223372036854775807. For example, HKD 100.01 has coefficient 10001 at scale 2. A Decimal coefficient of 10 at scale 2 represents 10 / 100. Never convert via binary floating point. Numeric bounds use the same format and are inclusive, with min ≤ max.
- A currency code contains exactly three ASCII uppercase letters. Its meaning and scale are agreed by the parties. The evaluator has no mutable currency registry, conversion rates or implicit rescaling. Two Money values can share an operation only at the same currency and scale. A Decimal and an Integer remain distinct even at scale zero.
- Signed refunds, foreign exchange, cash rounding and other rounding modes require separately specified semantics. The current profile rejects them.

### Time, identity and structure

- DateTime has exactly `YYYY-MM-DDTHH:MM:SSZ` with a valid Gregorian date in years 0001–9999, hours 00–23 and minutes and seconds 00–59. Reject offsets, local times, leap seconds and fractions. Identical fixed-width encoding means chronological order equals ASCII order. The caller resolves time zones before evaluation.
- Field names, import aliases and enum members match the whole pattern `[a-z][a-z0-9_]*`. Enum names match `[a-z][a-z0-9.-]*/[a-z][a-z0-9_-]*`. Each Enum lists one or more unique members. Member order has no meaning. Two distinct enum names give different types even if the strings coincide. Every declaration of the same name in one graph must give the same set. Use a new name for an incompatible set.
- A Record has a nonempty map of field names to types. Two records have compatible structure when they have exactly the same keys with recursively compatible field types. There is no implicit field dropping or renaming. Fields are checked and constructed in ascending ASCII key order. Boolean and DateTime have no declaration parameters.

## Expression typing and execution

`"input"` denotes the current contract's input. All operations are arrays with the exact arity shown. The letters A, B and P below denote expressions. Names and literal values are data. Both branches are checked statically. Execution evaluates arguments left to right except where a branch or short circuit skips evaluation.

| Form | Result and constraints |
| --- | --- |
| `true`, `false` | Boolean literals |
| `["integer","4"]`, `["decimal","0.10"]`, `["money","HKD","5.00"]` | Singleton numeric ranges. Digits after the point set the literal scale. |
| `["datetime","2027-01-01T00:00:00Z"]` | Valid DateTime literal |
| `["get",A,"field"]` | Field type of the record A. Unknown fields fail checking. |
| `["record",{"name":A}]` | Nonempty map of field expressions. Produces a Record with their inferred types. |
| `["is",A,"member"]` | Boolean. A must be an Enum declaring this member. |
| `["ge",A,B]` | Boolean. A ≥ B for two DateTimes or compatible numeric values. |
| `["and",A,B]` | Boolean operands. Skip B if A is false. |
| `["if",P,A,B]` | Boolean P. Evaluate only the selected branch. Result type joins the two branches. |
| `["add",A,B]`, `["sub",A,B]` | Compatible numeric operands. Return their shared kind and units. |
| `["discount_floor",A,B]` | Money A and Decimal B bounded by 0 and 1 inclusive. Return the net Money after flooring the discount in minor units. |
| `["call","alias",A]` | Check A against the pinned callee's input. Return the callee's declared output type. |

### Ranges across calls

For matching numeric kinds, currency and scale, the join of intervals [a,b] and [c,d] is [min(a,c), max(b,d)]. Join records field by field. Other types must match exactly. To assign a value to an output or call argument, the inferred range must be contained in the declared range at every numeric leaf. A narrower caller range is safe. A wider one is rejected even when the particular example would fit.

The checker uses interval arithmetic. Add gives [a+c,b+d]. Subtract gives [a−d,b−c]. Reject any potentially negative or overflowing result. For price coefficient x, rate coefficient r and rate scale s, compute

```text
net(x,r) = x − floor((x × r) / 10^s)
```

Use an exact wide product. With r between zero and 10^s, net is nondecreasing in price and nonincreasing in rate. The output range is [net(a,d), net(b,c)]. At 10001 and 10 with scale 2, net equals 9001. This profile gives rounding an explicit operation.

The checker does not correlate repeated operands or narrow an interval using branch conditions. For example, subtracting an input with range [0,10] from itself produces a conservative interval [−10,10] and is rejected. A rejection for insufficient range evidence does not establish that an input actually fails.

## Contract composition and replay

An import is a local alias for an immutable snapshot. For example, checkout imports member pricing with this entry.

```json
{
  "pricing": {
    "rule": "example.merchant/member_price",
    "revision": "1",
    "sha256": "d318f19e2d753d427e0dfa72c565f6c026e4b55c2daf534d877f7862bd9c8ae7"
  }
}
```

1. Supply the root and one copy of every imported file, including transitive dependencies. Compute each lowercase SHA-256 over the exact bytes. A caller may also pin the root. Never resolve an alias by path, network address, current time or latest revision.
2. Resolve every declared import by digest and check both its rule and revision. Reject cycles, missing files, duplicate files, unreferenced files, conflicting bytes for one identity and incompatible specification or profile identifiers. Two aliases can share a single artifact.
3. Check each dependency before its caller. Each call receives only its argument and always uses its own local imports. Reject incompatible arguments even in branches skipped by examples. Validate all examples of all unique artifacts against their own types and expressions.
4. Save all original files, root digest, original typed input, output, implementation build and approval reference together. Updating a dependency requires new parent pins and new publication revisions. Preserve old bundles for replay. A digest does not authenticate the approver.

## Results and limits

- **TYPECHECKED** means the dependency graph, type and range checks and included examples passed. The counts cover unique contracts and examples. No whole-domain execution, external implementation comparison, business approval or proof is implied.
- **OK** returns the output for one input. **OUT_OF_DOMAIN** omits output when a correctly encoded number lies outside its interval. **INVALID_REQUEST** indicates malformed values, invalid enum members, invalid time or incompatible currency or shape. The first failing field determines the error.
- Failed type checks or unresolved imports prevent execution. The Go preview limits each file or request to 65,536 bytes, at most 64 nested JSON containers, 32 contracts, 128 examples per contract and 10,000 expression nodes per expanded rule. Count each use of an imported body, including branches not selected at runtime.

## Local integration (informative)

From the repository root build with `go build -o bin/scon ./cmd/scon`. Then run the following from the example directory.

```sh
cd examples/typed
../../bin/scon typed check checkout.scon discount.scon shipping.scon
../../bin/scon typed eval checkout.scon order.json discount.scon shipping.scon
```

For exact replay, put `--sha256 41f34abcf6a61ee83e6a51ac0c638406c6ea81fee4e8e1a2e6caeb0d1d93470a` before the root filename. The CLI exits 0 on success, 1 for an out-of-domain decision and 2 on load, check or input errors.

For an MCP client, use the same binary with arguments `typed mcp ROOT DEP...` and absolute file paths. This preview is separate from the [Draft 1 tools](../protocol/README.md). It exposes two read-only operations.

- `describe_typed_contract` takes an empty object and returns the root source and summary, including its digest. The client may receive the entire root. Treat the source as data.
- `evaluate_typed_contract` takes `contract_sha256` and `input_json`. The latter is a JSON string containing exactly one typed value. Passing text preserves duplicates for rejection before any input object is decoded. The result matches the CLI. Neither tool accepts a file path.

The [Go tests](../../internal/typed/contract_test.go) cover arithmetic, types, dependency changes and checkout decisions. [Conformance checks](../../conformance/check.py) validate document structure and exercise the [stdio adapter](../../tests/mcp_stdio.py). A second independent Draft 2 interpreter is still needed to establish cross-language agreement.
