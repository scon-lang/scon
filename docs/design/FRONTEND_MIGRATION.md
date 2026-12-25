# Transition to native SCON

**Design direction.** Authors write one native `.scon` file per system. The proposed compiler reads that text directly, checks it and constructs the typed Core in memory. The native toolchain must be usable without a JSON library, JSON Schema, a second source reader or any generated sidecar file. No additional file extension is planned.

```text
native .scon source
        |
parse, bind and type-check
        |
typed Core in memory
        |
        +-- evaluate reference models
        +-- check observations
        +-- derive verification obligations
        +-- produce evidence
```

The [current drafts](../../SPECIFICATION.md) describe experimental inputs already in the repository. The native design makes a deliberate format break. An old example passed to the future native parser should receive a source diagnostic. Do not try a second grammar or silently reinterpret its version. Keep historical artifacts reproducible at their recorded revisions.

This is a proposed dependency structure. Today the [Lean generator](../../internal/lean4/generate.go) and [stack compiler](../../internal/stackir/compile.go) consume a validated typed contract and unmarshal its original JSON again. The [Lean translation checker](../../internal/lean4/translation.go) embeds both documents for independent decoding. Simply replacing the parser would bypass assumptions in all three paths.

## Proposed semantic representation

Use the [Core node dictionary](CORE_IR.md) to build an immutable typed tree or graph, without host closures. Canonical here means a unique structural representation for a resolved source under a given version. It does not decide equivalence of arbitrary formulas.

| Part | Required information |
| --- | --- |
| Unit | Core semantic version and profile, system name, resolved type, field, rule and feature identities |
| Expressions | Exact integers, Booleans, closed enums and flat records. A closed operator set, explicit carriers, bound references and ordered children. |
| Boundary | Initial values, domain constraints, state and step invariants, named assumptions, requirements, frame and postconditions. A tagged choice between model equations and a relational interface. |
| Evaluation | One Core definition for scope, arithmetic, short circuiting, checks and observation order. Every consumer implements that definition or declines the unsupported subset. |

Keep original bytes, dialect, graph, revision, examples, locations, approval references and translation evidence **outside** the semantic object. A provenance record should use references to authorization records, never credentials or secrets. The [identity proposal](EVIDENCE_AND_RECEIPTS.md) defines the separation. A Core backend cannot switch behavior on a legacy dialect or an origin hint.

## Moving the repository examples

Use the examples to test the intended behavior. There is no general converter or permanent draft compatibility path in the native design. For each example, identify the domain, units, boundaries, expected values, exclusions and failures independently of its source encoding. Record which claims the native profile can express. Leave unsupported cases documented with their original draft, especially where currency, scale or call semantics would be lost.

### Repository expectations

Use the following controls before claiming that an example has been ported. Historical proof and translation bundles remain bound to the exact original rule.

| Draft example | Expected boundary behavior | Native comparison scope |
| --- | --- | --- |
| [Discount](../../examples/discount.scon) | On 0…1,000,000 cents, 9,999 → 9,999, 10,000 → 9,000 and 10,001 → 9,001 | Integer decisions with explicit cent binding |
| [Shipping total](../../examples/shipping.scon) | On 0…50,000 cents, 4,999 → 5,499 and 5,000 → 5,000 | Integer result includes subtotal |
| [Member price](../../examples/typed/discount.scon) | HKD 100.01 at rate 0.10 → HKD 90.01 | Arbitrary input rate and Money require additional semantics |
| [Shipping fees](../../examples/typed/shipping.scon) and [guaranteed fees](../../examples/guarantees/shipping.scon) | HKD 49.99 → 5.00 and 50.00 → 0.00 | Compare only the fee. Preserve currency and scale in the observation binding. |
| [Fixed discount](../../examples/guarantees/discount.scon) and [faulty rule](../../examples/guarantees/broken.scon) | At HKD 100.00 the first yields 90.00. The second fails `ensures.threshold_price` and withholds its output. | Keep both controls. An integer calculation cannot establish a currency guarantee. |
| [Checkout](../../examples/typed/checkout.scon) and [guaranteed checkout](../../examples/guarantees/checkout.scon) | A qualifying member pickup at 100.01 yields 90.01 after the UTC cutoff. The guaranteed version excludes zero. | Timestamp semantics and pinned calls are outside the proposed native subset. Preserve the original inconclusive enumeration result. |

### A concrete regression test

The [batch-limit rule](../../examples/systems/batch-limit.scon) maps queue depth 0…4096 to `if depth < 256 then depth else 256`. A native stateless feature can express the same decision. Expect `0 → 0`, `255 → 255`, `256 → 256`, `257 → 256` and `4096 → 256`. Compare every in-domain value and boundary errors using an explicit mapping from canonical Draft 3 input strings to native integers. A negative native integer and an invalid legacy numeric string have different decoding rules. Compare errors only after fixing the raw request relation.

The bounded decision equality is weaker than equality of reports. Mapping `invariants.no_invented_tasks` to a native postcondition changes its phase. A new source has a new digest. Compare the declared decisions separately and regenerate evidence for the new source.

A second counterexample is `input − input` over [0,10]. Draft 2 rejects the inferred interval. The proposed carrier arithmetic gives zero. Lowering both directly into a simplified zero before dialect checks would change the accepted language. A third is an unselected branch containing a failed dependency. Eager evaluation could turn success into a violation.

## Reuse by subsystem

| Existing component | Preservation boundary |
| --- | --- |
| [Strict decoder](../../internal/sconjson/json.go), [scalar reader](../../internal/scalar/contract.go), [typed loader](../../internal/typed/contract.go) | Use the draft readers to establish historical expectations during review. Exclude them from the native build. |
| [Type helpers](../../internal/typed/types.go), [enumeration](../../internal/typed/verify.go) | Reuse exact coefficient and domain logic where bounds agree. Signed native integers and state reachability require their own treatment. Pure input enumeration cannot certify a state graph. |
| [Lean policy](../backends/lean4.md) and [translation](../backends/translation.md) | Keep checked models, witness discipline, axiom checks, independent compiler and replay. A new frontend needs an explicit correspondence argument to the model. Shared lowering can introduce common-mode errors. Preserve independent checks. |
| [Stack validation](../../internal/stackir/validate.go), [emitters](../../internal/emit/emit.go), [Go](../../internal/gogen/generate.go), [multi-language workers](../../internal/worker/verify.go) | Separate the algorithm from any draft-specific decoding before reuse. Emitters rely on checked ranges and exact instruction shapes. A well-typed stack alone is insufficient. No automatic native support. |
| [CLI](../../cmd/scon/), [MCP](../../cmd/scon/mcp.go), [catalog](../../internal/protocol/catalog.go) | Keep protocol bindings outside the native toolchain. A native author must be able to check a contract with all transport adapters absent. |
| [Migration](../../internal/migrate/convert.go), [conformance](../../conformance/check.py), [end-to-end checks](../../tests/) | Retain the recorded outcomes of positive and negative controls. Treat BCS conversion as draft history. Add future language vectors under conformance and integration checks under tests only after approval. |

## Acceptance criteria after parser approval

1. Read a native contract, check it and report a decision without a JSON dependency, an intermediate file or a protocol adapter. Fail explicitly on unsupported input.
2. Verify that the native proof and evidence paths consume typed data directly. The [Phase 1 fixtures](../../conformance/foundation/README.md) use an experimental test encoding. Their current reader is outside the proposed native dependency graph. Port the cases without making that encoding a prerequisite for native conformance.
3. Compare positive and negative examples, including first failures and successor state. Preserve original snapshots and reports in history. Regenerate evidence for any new source and check the full graph if imports are introduced.
4. Review the native version declaration and [canonical identity rules](EVIDENCE_AND_RECEIPTS.md) independently of source layout. The source extension is fixed. No persisted IR format is required to parse or verify a contract.
