# Two frontends and a preservation plan

**Architecture proposal only.** No source suffix, magic header, identifier, IR encoding or command is allocated. The [current specification](../../SPECIFICATION.md) continues to select Drafts 1–3 by exact specification and profile. No existing byte sequence needs conversion.

## Separate four concerns

1. **Source identity.** Archive exact bytes for every unit, including comments, whitespace and line endings. Keep the original digest, revision, pins and approval record.
2. **Meaning.** Each frontend validates its own syntax, dialect and profile. Native source lowers to a dialect-free Core. Treat Drafts 1–3 as frozen compatibility references. Only a separately validated overlap translator can enter Core.
3. **Interchange.** JSON can remain the official source encoding for existing drafts. A future versioned JSON serialization of the semantic model could support tools. Its canonical byte rules, required fields and round-trip conditions need independent review.
4. **Execution and evidence.** An interpreter, proof generator or narrower executable IR consumes only a subset whose semantics it can preserve. Each report identifies the exact input to that stage.

```text
legacy JSON bytes                          native source
        |                                        |
frozen reader and graph checks             bind and check
        |                 |                      |
original backends      exact overlap only        |
and replay                +-----------> Core IR v1
                             |          |         |
                        model steps   symbolic   observation
                        and search    checks     checks
```

This is a proposed dependency structure. Today the [Lean generator](../../internal/lean4/generate.go) and [stack compiler](../../internal/stackir/compile.go) consume a validated typed contract and unmarshal its original JSON again. The [Lean translation checker](../../internal/lean4/translation.go) embeds both documents for independent decoding. Simply replacing the parser would bypass assumptions in all three paths.

## Proposed semantic representation

Use an immutable typed tree or graph, without host closures. Canonical here means a unique structural representation for a resolved source under a given version. It does not decide equivalence of arbitrary formulas.

| Part | Required information |
| --- | --- |
| Unit | Core semantic version and profile, system name, resolved type, field, rule and feature identities |
| Expressions | Exact integers, Booleans, closed enums and flat records. A closed operator set, explicit carriers, bound references and ordered children. |
| Boundary | Initial values, domain constraints, state and step invariants, named assumptions, requirements, frame and postconditions. A tagged choice between model equations and a relational interface. |
| Evaluation | One Core definition for scope, arithmetic, short circuiting, checks and observation order. Every consumer implements that definition or declines the unsupported subset. |

Keep original bytes, dialect, graph, revision, examples, locations, approval references and translation evidence **outside** the semantic object. A provenance record should use references to authorization records, never credentials or secrets. The [identity proposal](EVIDENCE_AND_RECEIPTS.md) defines the separation. A Core backend cannot switch behavior on a legacy dialect or an origin hint.

### Conditions for admitting an overlap translation

First validate the entire legacy input, including unused branches and all pinned examples, under its frozen rules. Define a domain mapping and compare acceptance, result presence and value, failures and ordered checks in both directions on the promised scope. Check original labels and units as well as numeric results. Require explicit evidence of the mapping. An adapter may present an externally bound integer as cents only when the claim names that binding. Reject direct translation if the source needs semantics missing from Core. Leave the original tools available. A projected arithmetic comparison cannot authorize a full conversion or share a report identity.

## Mapping and compatibility

| Source | Shared interpretation | Required distinction or rejection |
| --- | --- | --- |
| Draft 1 bounded cent rule | Stateless operation, input and result, exact comparisons, arithmetic and conditional | Preserve nonnegative reached intermediates, positive literal floor divisor, wide sums and whole-domain validation. Do not synthesize native guarantees. |
| Draft 2 typed graph | Possible stateless projection only for supported scalar or flat values | Keep conservative interval admission, currency, scales, record order, UTC and calls. Reject an attempted export to a native subset that cannot represent them. |
| Draft 3 guarantee maps | Input requirements and named result checks | Retain the last call phase, property IDs and failed-child semantics on the legacy path. Reject translation where those observations cannot be preserved. No persistence may be inferred. |
| Native stateless feature | Empty product state, shared Boolean and integer nodes | Compare only after checking domains, arithmetic, status and observation mappings. Native signed values need separate range justification. |
| Native stateful feature | Explicit state, candidate and transition checks | No mapping to a single legacy scalar call or current stack backend. Report unsupported. |

### A concrete overlap test

The [batch-limit rule](../../examples/systems/batch-limit.scon) maps queue depth 0…4096 to `if depth < 256 then depth else 256`. A native stateless feature can express the same decision. Expect `0 → 0`, `255 → 255`, `256 → 256`, `257 → 256` and `4096 → 256`. Compare every in-domain value and boundary errors using an explicit mapping from canonical Draft 3 input strings to native integers. A negative native integer and an invalid legacy numeric string have different decoding rules. Compare errors only after fixing the raw request relation.

The bounded decision equality is weaker than equality of reports. Mapping `invariants.no_invented_tasks` to a native postcondition changes its phase. A new source has a new digest. Preserve the original execution path and record the observation projection used in any comparison.

A second counterexample is `input − input` over [0,10]. Draft 2 rejects the inferred interval. The proposed carrier arithmetic gives zero. Lowering both directly into a simplified zero before dialect checks would change the accepted language. A third is an unselected branch containing a failed dependency. Eager evaluation could turn success into a violation.

## Reuse by subsystem

| Existing component | Preservation boundary |
| --- | --- |
| [Strict decoder](../../internal/sconjson/json.go), [scalar reader](../../internal/scalar/contract.go), [typed loader](../../internal/typed/contract.go) | Retain original paths as compatibility references. Isolate byte decoding, validation and graph resolution. Closures can remain a differential oracle. |
| [Type helpers](../../internal/typed/types.go), [enumeration](../../internal/typed/verify.go) | Reuse exact coefficient and domain logic where bounds agree. Signed native integers and state reachability require their own treatment. Pure input enumeration cannot certify a state graph. |
| [Lean policy](../backends/lean4.md) and [translation](../backends/translation.md) | Keep checked models, witness discipline, axiom checks, independent compiler and replay. A new frontend needs an explicit correspondence argument to the model. Shared lowering can introduce common-mode errors. Preserve independent checks. |
| [Stack validation](../../internal/stackir/validate.go), [emitters](../../internal/emit/emit.go), [Go](../../internal/gogen/generate.go), [multi-language workers](../../internal/worker/verify.go) | Reuse unchanged for matching legacy artifacts. Emitters rely on checked ranges and exact instruction shapes. A well-typed stack alone is insufficient. No automatic native support. |
| [CLI](../../cmd/scon/), [MCP](../../cmd/scon/mcp.go), [catalog](../../internal/protocol/catalog.go) | Keep command names, raw digest handling, tool schemas, local access, exit statuses and replay semantics unchanged. No protocol negotiation or registry work in this review. |
| [Migration](../../internal/migrate/convert.go), [conformance](../../conformance/check.py), [end-to-end checks](../../tests/) | Retain BCS conversion and historical fixtures. Keep both negative controls and accepted bundles. Add future language vectors under conformance and integration checks under tests only after approval. |

## Adoption gates after review

1. Preserve the exact legacy entry points. Prefer explicit source selection and a mandatory self-identifying native version for a later experiment. Consider a separate experimental suffix. Reject conflicts, unknown versions and ambiguous input. Never parse failed JSON as native or infer meaning from a filename.
2. Define a versioned structural comparison and a projection of observable behavior. For a legacy replacement compare validity, domain, output presence and value, status, first failed identity, reached checks, dependency pins and evidence scope. For native steps include successor state. Preserve legacy reports through the old path wherever byte replay is required.
3. Run a shadow comparison on unchanged legacy fixtures, malformed vectors, simultaneous failures, skewed pins, exclusions and unsupported graphs. Compare independently implemented semantics as well as frontend agreement. Matching bugs in two consumers of the same lowering are possible.
4. For any later opt-in conversion, retain originals and emit a separate graph, recording old and new identities. Recompute dependency pins from leaves through every ancestor, apply revision rules, revalidate, rerun checks and obtain fresh binding review. Never promote old evidence to the new artifact.
5. Keep the old reader available if any comparison fails. Roll back by selecting the archived graph and its original reader. Do not overwrite a failing fixture or silently relax acceptance.

**Open.** Choose the source envelope and extension, determine whether JSON interchange is public or internal, and decide which observables must match across genuinely different versions. Review the proposed canonicalization rules and agree on independent cross-reader vectors before assigning a public serialization.
