# Core identity and trace conformance receipts

**Companion to [SIP 0002](../../proposals/0002-language-foundation.md), proposed for discussion.** All version names and constructors here are provisional. This document describes data and judgments only. It adds no endpoint, registry, signing service or change to [Protocol Draft 1](../../spec/protocol/README.md).

## Three identities answer three questions

| Identifier | Proposed definition | What equality establishes |
| --- | --- | --- |
| `source_sha256` | Existing lowercase SHA-256 of the exact original bytes per artifact. Preserve the root, revision and pinned graph. | Same source bytes under the digest assumption |
| `contract_ir_hash` | Domain-separated digest of the canonical Core object below | Same normalized, labeled contract structure for that Core version |
| `receipt_id` | Domain-separated digest of the canonical unsigned evidence body including its evidence, trace and binding references | Same recorded claim and supporting references, independent of signature envelope |

A semantically equivalent rewrite can have a different Core hash. Two source encodings may share one Core hash only when their independently checked translations yield the same Core object. Never transfer source approval, proof credit or observation authority by comparing IR hashes alone.

## Candidate canonicalization profile

1. Validate and resolve into the [dialect-free Core](FRONTEND_MIGRATION.md). Refuse unsupported constructs and incomplete frames. Keep source paths, comments, source hashes, formatting, origin dialect and translation reports outside Core. Retain the Core version, system and type names, all domains, rule signatures, initializers, feature modes, frame sets, equations, checks and labels. An identifier rename may change the hash.
2. Use closed, explicitly tagged JSON nodes. Use maps for named declarations and enum case sets, arrays for ordered children and positional parameters. Represent frame sets as ascending ASCII arrays. Represent checks by phase in evaluation order and by ascending ASCII label within each phase. Use empty arrays and maps for empty groups. No implicit nulls. Represent every mathematical integer as a canonical signed decimal string, with zero written `"0"`. Reject duplicate keys before binding, unknown fields, unexpected numbers, invalid Unicode and unresolved names.
3. Preserve identifier spelling, nominal distinctions and argument order. After validating the syntax, erase grouping parentheses and layout. Normalize `k * a` and `a * k` to `mul_const(k,a)` when exactly one operand is a signed literal. For two literals keep the left one as coefficient and the right as the operand. Never fold or sort literal pairs. No chained products, nested product as a direct operand, or unary minus on expressions. A signed literal is already one integer. Lower `p => q` to `if p then q else true` and `p <=> q` to Boolean equality. Represent explicit `unchanged` as a frame set, deriving copies during model evaluation. A hand-written identity equation alone need not imply an observed frame label. Do not simplify arbitrary formulas or drop labels.
4. Apply [RFC 8785 JSON Canonicalization Scheme](https://www.rfc-editor.org/rfc/rfc8785) to the object and encode as UTF-8 with no BOM or trailing newline. Use ASCII domain tags and a single zero byte as separator. Let `H(tag,x) = lowerhex(SHA-256(ASCII(tag) || 0x00 || JCS(x)))`. Proposed tags are `scon/core/1`, `scon/binding/1`, `scon/trace/1`, `scon/evidence/1` for Core, binding, trace and receipt body respectively. Source hashes keep their original byte rule.

For example, an integer literal node could serialize as `{"kind":"int","value":"-3"}`. A label change or reordering operands outside the explicit multiplication rule changes the canonical object. Formatting-only changes must leave it unchanged. **Outstanding before interoperability** are the complete node dictionary, version negotiation and negative and positive byte vectors from independent readers. No canonical ID is assigned by this review.

## Evidence algebra, proposed version 1

This is an abstract schema, independent of a transport. All fields are required unless marked optional. A Ref contains an artifact kind, version and digest. Claim identifiers name the exact proposition including scope and applicable bindings.

```text
Body = {
  version, contract_ir_hash, source_refs: List<Ref>, translation_refs: List<Ref>,
  claim_id, scope, assumptions: List<Premise>, binding_id: Option<Ref>,
  method, tools: List<Ref>, tcb: List<TrustItem>, limits, coverage,
  trace_id: Option<Ref>, verdict, witness_or_proof: Support
}
Premise = { owner, label, predicate_ref, basis }
Basis = Observed(Ref) | Assumed | Discharged(Ref) | Failed(Ref) | Unknown
Scope = Step(index) | Trace(start,end) | Reachable(initial)
      | Domain(bounds) | Theorem(statement_ref)
Method = Replay | Enumeration | Symbolic | KernelCheck
Verdict = Conforms | Violates | Excluded | Exhaustive | Checked
        | Open | Incomplete | Unsupported | Invalid
Support = Observation(Ref) | Counterexample(Ref,phase,labelOrTarget)
        | Exclusion(owner,label,Ref) | CoverageReport(Ref)
        | Proof(statement_ref,proof_ref,checker_ref,axioms)
        | Diagnostic(reason,optional_ref)
Receipt = { receipt_id, body: Body, attestations: List<Attestation> }
```

- `Conforms` requires Replay, a binding, a trace, a step or trace scope and Observation. `Violates` requires a concrete counterexample under the named claim. `Excluded` requires an identified false premise and its owner. Record malformed requests separately. Never count an exclusion as a conforming request.
- `Exhaustive` requires a complete CoverageReport for the stated finite domain or reachable set, with witnesses and exclusion counts. `Checked` requires a named theorem, proof, trusted checker and dependencies. A generated obligation or bare solver answer cannot receive this constructor.
- `Open`, `Incomplete`, `Unsupported` and `Invalid` require a Diagnostic. Keep actual budgets, coverage and unverified assumptions even on failure. A replay method cannot confer an implementation-wide theorem. A transition proof cannot certify the observation binding.
- Evidence validation checks the method, scope and support combination, presence of referenced artifacts, and definition of each trust assumption. A missing artifact leaves verification incomplete. A broken digest invalidates that evidence. Record contradictions as separate claims for investigation. Never collapse a disagreement into success.

## Trace protocol for offline replay

A binding identifies the implementation build or endpoint under observation, contract, units, value decoding, state projection, authority for environment facts, observation boundary, ordering and completeness expectations. A trace names that binding and an ordered list of records `(index, pre, feature, request, response, post)`. Represent response as a tagged success with value or Unit, a reported exclusion or an explicit failure. Distinguish missing evidence from an observed absence of a required value. Retain authenticated provenance separately from the contract.

1. Pin the Core, binding, original sources and trace. Verify identity and select the exact observation scope. A trace starting in an arbitrary valid state supports only conditional claims unless a prefix establishes reachability.
2. Check order and adjacent state continuity. A missing index, unavailable pre-state or uncertain decoding leaves the affected trace incomplete. An observed, attributable breach of a binding's continuity requirement is a separate binding violation.
3. Apply [observation semantics](FORMAL_SEMANTICS.md). For admitted requests compare the actual pair with the model equations if present and all guarantees. An observed explicit provider failure on an admitted request violates a required response. Missing telemetry alone cannot establish that failure.
4. Record the first failing index, phase and label or target with a replayable witness. A false premise yields an Excluded step. Keep the segment continuous only if the observed response matches that exclusion (owner, phase, first label and no payload), both states are observed and equal, and the adjacent record links hold. Never infer rollback. A missing observation, unexpected response or mutation breaks continuity. Missing data leaves the claim Incomplete. A confirmed mismatch violates the exact replay binding where it promises matching exclusion and stasis. Keep that finding separate from the excluded provider claim.
5. For a complete segment require at least one admitted step, every admitted step conforming, and every exclusion meeting rule 4 before reporting Conforms for the admitted steps in that segment. Record separate conforming and excluded counts and the excluded indices. An all-excluded segment remains continuous and receives Excluded with the first exclusion and the full exclusion list. An empty segment is Incomplete. A confirmed failure can stand on a complete prefix despite a missing suffix. Report the scope and recompute the receipt ID from its unsigned body.

For example, from balances (10,0), move 6, attempt 5, then move 4. Observing (4,6), (4,6), (0,10) with matching success, `requires.funds` exclusion and success yields one continuous segment, two conforming decisions and one exclusion. If the second post-state is unavailable, equality with the next pre-state cannot be assumed.

For the [scheduler](SYNTAX_ALTERNATIVES.md), from `pending=4, active=true`, granting 1 and leaving 3 with `active=true` conforms. Granting 1 and leaving 2 violates `ensures.accounted`. Leaving 3 but setting `active=false` violates the frame first. An unavailable successor yields Incomplete. These are predicted judgments, with no receipt or signature generated.

## Attestation and disclosure

A future attestation can bind the canonical body as the payload of a standard [JSON Web Signature](https://www.rfc-editor.org/rfc/rfc7515) using an established library and a separately approved trust policy. Require protected algorithm, key identity and receipt type, an allowed signature algorithm, signer authorization and a verification context. Reject unsigned claims where signed evidence is required. Verify the exact canonical payload and recompute the ID before interpreting the verdict. Additional attestations do not change the body. Record signature validity separately from semantic replay. A signature establishes provenance under the key policy. It cannot prove that observations were complete or truthful.

Keep sensitive observations and private reports local. A digest can identify or correlate data. Share only authorized material. If redaction prevents replay, mark the affected claim incomplete. Key lifecycle, trust roots, freshness, anti-replay context, privacy policy, capture integrity and transport remain open. No cryptographic protocol is adopted here.
