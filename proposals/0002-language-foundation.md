# SIP 0002 · SCON language foundation review

**Status — Phases 1 and 2 complete.** The [Lean model and conformance vectors](../conformance/foundation/README.md) check the proposed step semantics (Phase 1), and [SIP 0003](0003-native-source.md), [Core IR](../docs/design/CORE_IR.md) and the [zero-JSON Core IR checks](../conformance/core_ir/README.md) lock Candidate A (`scon 0.1`) and canonical hashing (Phase 2). The existing [SIP 0001 on the system model](0001-system-model.md) retains its number and status. Drafts 1–3 remain unchanged in [SPECIFICATION.md](../SPECIFICATION.md). Phase 3 implements the [native Go frontend](../internal/core/ir.go). Native verification and unsigned replay remain experimental in Phases 4 and 5.

**Declare. Constrain. Verify.**

## Recommendation

Define SCON over finite, discrete steps. Separate a deterministic **reference model** that computes a candidate from a **behavioral contract** that judges supplied responses without prescribing a choice. Keep the environment, caller and provider obligations distinct. Use a single native frontend and `.scon` as the only contract file extension. Parsing, type checking, the semantic IR, verification and evidence replay must work without JSON. SIP 0003 selects explicit braces and `pre.` / `post.` for native 0.1.

This review pauses feature expansion, new generation targets, registries, enterprise capabilities and further protocol work. The experimental native reader leaves historical draft files unchanged.

## What has authority?

| Status | Interpretation |
| --- | --- |
| Normative for existing versions | The [SCON Specification](../SPECIFICATION.md) and the selected [language and protocol drafts](../spec/README.md). They alone define the existing versions in scope. |
| Implemented or observed | [Architecture audit](../docs/design/EXISTING_ARCHITECTURE_AUDIT.md). Source observations, saved evidence and local CLI runs have different scopes. |
| Proposed | Extensions beyond the finite 0.1 core, including general contract composition and signed evidence. |
| Unresolved | Interoperability commitments and a portable evidence format. Nothing here changes old approvals. |

## Why start here?

Draft 1–3 `.scon` files are restricted JSON instances of a purpose-built contract model. JSON Schema checks their structure. The drafts already define many semantic choices, including arithmetic, units, invocation order and exclusions. Preserve that investment. The major missing abstraction is a system whose state survives a call.

A concrete example is a queue with 257 waiting tasks. The [working batch rule](../examples/systems/batch-limit.scon) returns 256. A system might return 256 and forget to remove those tasks. The current rule has no successor state to inspect. The following **candidate A** fragment illustrates the extra observation in a single-threaded model with no arrivals during the step.

```text
system Queue {
  state waiting: Int[0..4096] = 257
  rule batch(n: Int) -> Int = if n < 256 then n else 256
  feature admit() -> Int[0..256] {
    next waiting = pre.waiting - batch(pre.waiting)
    result = batch(pre.waiting)
    ensures accounted: post.waiting + result == pre.waiting
    ensures full: result == 256 or post.waiting == 0
  }
}
```

The first step proposes 256 and leaves 1. The second proposes 1 and leaves 0. The third proposes 0 and leaves 0. A faulty version that frames `waiting` unchanged would fail `accounted` on the first request. The result bound alone could never detect that mistake. An unobserved concurrent arrival would invalidate this simple binding.

## Review package

| Read in order | Decision it supports |
| --- | --- |
| [1. Existing architecture](../docs/design/EXISTING_ARCHITECTURE_AUDIT.md) | Which semantics and evidence survive a change in syntax? |
| [2. Philosophy](../PHILOSOPHY.md) and [language design](../docs/design/LANGUAGE_DESIGN.md) | What should remain small, and which ideas from other languages justify inclusion? |
| [3. Mathematical foundation](../docs/design/MATHEMATICAL_FOUNDATION.md) | What is a system, an allowed step, composition, refinement and implementation satisfaction? |
| [4. Contract model](../docs/design/CONTRACT_MODEL.md) | Which obligations belong to the environment, caller and provider? |
| [5. Type system](../docs/design/TYPE_SYSTEM.md) and [formal semantics](../docs/design/FORMAL_SEMANTICS.md) | Which expressions are legal and how does each request succeed, fail or remain unresolved? |
| [6. Verification model](../docs/design/VERIFICATION_MODEL.md) | What can finite exploration, a checked theorem or a replay actually establish? |
| [7. Syntax alternatives](../docs/design/SYNTAX_ALTERNATIVES.md) | How do three notations handle the same six systems, defects and boundary decisions? |
| [8. Frontend migration](../docs/design/FRONTEND_MIGRATION.md) | How can we move the repository examples to native source and preserve meaningful checks? |
| [9. Evidence and receipts](../docs/design/EVIDENCE_AND_RECEIPTS.md) | Which identities, bindings and observations support a replayable claim? |

## Changes after external review

- A behavioral contract can permit several choices. Check its feasibility separately from the response an implementation supplied. Preserve candidate and guarantee separation for executable models.
- Extend the proposed finite core with enums, flat records, constant multiplication and positive-literal floor division. [Draft 1](../spec/language/README.md) offers `div_floor`. [Draft 2](../spec/language/draft-2.md) and its Draft 3 extension offer specialized `discount_floor`. Neither exposes general multiplication or division. Fixed-rate arithmetic is expressible in the revised proposal. Currency, scale, dynamic rates, nested records, timestamps and graph semantics still prevent a full compatibility claim.
- Permit pre-state in assumptions. Introduce shared step invariants, explicit grouped frames, implication and equivalence. Plan tagged payload results separately.
- Use QF_LIA after encoding finite types for eligible symbolic problems. Keep small-domain search for witnesses. General relational feasibility can require quantifier alternation. No solver timings have been measured.
- Keep historical validation and failure rules outside Core IR v1. Use the repository examples as regression cases without retaining a second frontend. Review [canonical identity and trace receipts](../docs/design/EVIDENCE_AND_RECEIPTS.md) alongside language design, without adding protocol functionality.

## Phase 1 clarifications for review

- [Trace replay](../docs/design/EVIDENCE_AND_RECEIPTS.md) can cross a correctly reported exclusion with observed state equality. Keep separate counts and withhold conformance on all-excluded segments.
- [Arithmetic](../docs/design/TYPE_SYSTEM.md) normalizes either order of one constant and an expression to `mul_const(k,a)`. Two literals use the left coefficient. Directly nested products, chained multiplication and general unary negation are outside the proposed grammar.
- The [evaluation rules](../docs/design/FORMAL_SEMANTICS.md) and [typing judgments](../docs/design/TYPE_SYSTEM.md) explicitly cover enum cases, record construction, projection and signed floor division by positive literals.
- Include a [stateless relation](../docs/design/VERIFICATION_MODEL.md) with empty frames and more than one permitted result. Distinguish the sole empty state from an unobserved state.

## Decisions for language review

| Question | Working recommendation | Reason to reconsider |
| --- | --- | --- |
| What is the minimum useful scope? | Finite reference steps and relational observation checks. Pure decisions have empty state. | Begin with pure decisions alone if an independent reader cannot implement the step rules from the text. |
| How is a result selected? | Simultaneous model equations or an external candidate for a relation. Explicit frame in both modes. | Relational exploration requires all allowed successors. A strategy witnessing one choice can miss a failure. |
| Where do bounds apply? | Exact signed intermediate integers and bounded storage, input and result domains. Check every admitted candidate. | Static interval rejection may simplify some targets but loses guarded operations and changes which source is accepted. |
| Which clauses are distinct? | Separate assumptions and caller requirements. Require postconditions for relations. Check shared step and state invariants. | Review whether to warn on models that have only structural checks. |
| How much composition? | Local total rules and conjunction first. Keep draft-specific call behavior out of the native core. | Native imports need explicit revision, failure, state ownership and circularity rules. |
| Which notation applies? | SIP 0003 specifies braces for 0.1. | Revisit future versions using measured semantic errors, accessibility and repair effort. |
| What counts as verification? | Report reachable safety, induction, non-vacuity, translation and implementation evidence separately. | Decide which uncovered features block overall success and which observations future adapters must preserve. |
| What does a native author need? | One `.scon` file. The compiler builds a typed IR in memory. No JSON reader, schema, intermediate file or fallback is required. | The header is `scon 0.1`. Portable diagnostic encoding remains open. |

## Native source acceptance (Phase 2)

[SIP 0003](0003-native-source.md) locks the Candidate A brace notation as the SCON 0.1 native grammar, including context-sensitive `-` lexing, 30 reserved words, multiline `enum`/`record` braces, surface `!=`/`>`/`>=` desugaring, one `.scon` extension and a zero-JSON build boundary. The [Core node dictionary and canonical byte grammar](../docs/design/CORE_IR.md) and [Phase 2 verification suite](../conformance/core_ir/README.md) verify expression and full-system `contract_ir_hash` digests independently of JSON.

## Gate before frontend implementation

Phase 1 uses the [pinned Lean version](../lean-toolchain) and [language-neutral vectors](../conformance/foundation/vectors.json). The following obligations concern the elaborated core. Source binding, complete frame validation and coverage of every future expression form remain separate work.

1. Derive uniqueness of model candidates from total typed expressions and complete simultaneous frames. Prove determinism of the ordered observation judgment for a fixed pair. Do not claim uniqueness of relational outputs.
2. Prove accepted steps preserve V and satisfy W. Separately prove by induction that valid initialization and preservation of an auxiliary J implying V establish reachable safety **including absence of failed admitted attempts**. The induction premise must cover raw candidates before filtering.
3. Mechanize the [unreachable state counterexample](../docs/design/MATHEMATICAL_FOUNDATION.md) to the converse. Show both reachable safety from zero and failure of the stronger induction check at 2. Include a reachable broken case as a negative control.
4. Require a reproducible kernel check with named statements, pinned toolchain, axiom inspection and no placeholders. Archive the exact inputs and output. Require independent, language-neutral conformance vectors for the [six models](../docs/design/VERIFICATION_MODEL.md), relational response pairs, frames, signed division, enum and record rejection, error priority and incomplete traces. Each vector should include scope, initial state, requests, any observations, expected judgments, successor and first failure.
5. Require review and authorized publication of those vectors before parser implementation. The [replay guide](../conformance/foundation/README.md) distinguishes the Lean claims from the independent example checks.

**Parser gate.** Both Phase 1 (Lean mechanization and foundation vectors) and Phase 2 (Candidate A sign-off in [SIP 0003](0003-native-source.md) and canonical Core IR vectors) are now complete. Phase 3 implements the native Go parser, binder/type checker and evaluator against these frozen fixtures.

## Review and implementation sequence

| Order | Work | Exit evidence |
| --- | --- | --- |
| 1 | Mechanize the step model and check independent reference vectors. | Checked foundational statements and reviewed, published independent vectors before frontend work. |
| 2 | Specify the minimal Core node dictionary, canonicalization and independent reader comparison. | Agreement on canonical bytes, digests, failures and binding requirements for positive and negative vectors. |
| 3 | Document expected behavior for each repository example. | Boundary results, exclusions, failing controls and unsupported features are recorded independently of the draft encoding. |
| 4 | Compare the three notations with authors and agents. Review one grammar and source envelope. | Recorded decision and explicit approval for parser work. |
| 5 | Implement in isolation, starting with pure features and observation checks, then state and eligible symbolic verification. | Independent agreement on scope, state counts, witnesses, failure order and incomplete searches. |
| 6 | Evaluate existing proof and execution paths on justified subsets. | Correspondence argument and retained positive and negative controls. |

Phase 1 leaves the existing protocol, evidence bundles and language versions unchanged.
