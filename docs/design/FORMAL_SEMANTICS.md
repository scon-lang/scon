# Formal semantics of one proposed step

**Review proposal.** This is a language-independent definition for the [finite model](MATHEMATICAL_FOUNDATION.md). Outcome words below are mathematical constructors, with no assigned wire spelling, exit code or protocol change. Existing [Draft 3 invocation rules](../../spec/language/draft-3.md) still apply to Draft 3.

## Elaboration

Resolve names, check all [types and scopes](TYPE_SYSTEM.md), reject cyclic rule references, duplicate labels, incomplete frames and equations inconsistent with the feature mode, and associate each clause with its owner, phase and name. Normalize by ASCII name within unordered maps. Retain positional rule arguments and expression child order. A malformed specification has no evaluation relation. Distinguish a syntax or type error from a reader lacking support for a version.

For each field evaluate its closed initializer. Check domain membership in field order, then invariants in label order. An invalid initial tuple or failed invariant is an initialization violation with no starting state. An empty state initializes to `()`. A supplied state outside its domain or violating an invariant is an invalid starting observation. A well-formed observed state alone carries no reachability certificate.

## Expression relation

Write `ρ ⊢ e ⇓ v` for evaluation in a typed environment, under fixed rule definitions. This relation is independent of machine arithmetic.

```text
ρ ⊢ literal ⇓ its value                     ρ ⊢ name ⇓ ρ(name)

c ∈ cases(E)                            ρ ⊢ e ⇓ R{…,f ↦ v,…}
──────────────────                      ───────────────────────
ρ ⊢ E.c ⇓ (E,c)                         ρ ⊢ e.f ⇓ v

fields(R) = (f₁,…,fₙ) in ASCII order    ρ ⊢ e₁ ⇓ v₁ … ρ ⊢ eₙ ⇓ vₙ
────────────────────────────────────────────────────────────────────
ρ ⊢ R{fᵢ = eᵢ} ⇓ R{f₁ ↦ v₁,…,fₙ ↦ vₙ}

ρ ⊢ a ⇓ z    d is a positive literal    d*q ≤ z < d*(q+1)
──────────────────────────────────────────────────────────
ρ ⊢ div_floor(a,d) ⇓ q

ρ ⊢ a ⇓ u     ρ ⊢ b ⇓ v                    ρ ⊢ p ⇓ b
──────────────────────────                  ──────────────────
ρ ⊢ a op b ⇓ op(u,v)                       ρ ⊢ not p ⇓ ¬b

ρ ⊢ p ⇓ true    ρ ⊢ a ⇓ u                  ρ ⊢ p ⇓ false    ρ ⊢ b ⇓ v
──────────────────────────────              ──────────────────────────────
ρ ⊢ if p then a else b ⇓ u                 ρ ⊢ if p then a else b ⇓ v

ρ ⊢ e₁ ⇓ v₁ … ρ ⊢ eₙ ⇓ vₙ     [p₁↦v₁,…,pₙ↦vₙ] ⊢ body(r) ⇓ w
────────────────────────────────────────────────────────────────
ρ ⊢ r(e₁,…,eₙ) ⇓ w
```

Premises are evaluated left to right. Strict `op` is exact integer addition, subtraction, multiplication by a literal, integer order (`<`, `<=`, `>`, `>=`) or equality (`==`, `!=`) on the same carrier. In Core IR, `a != b`, `a > b` and `a >= b` lower to `not(eq(a,b))`, `not(le(a,b))` and `not(lt(a,b))` respectively, preserving left-to-right operand order. Equality compares mathematical values. Evaluation of `a and b` follows `if a then b else false`. Evaluation of `a or b` follows `if a then true else b`. `p => q` follows `if p then q else true`. `p <=> q` is strict Boolean equality. Use the [floor inequality](TYPE_SYSTEM.md) even for negative dividends. Evaluate record fields in ASCII name order, project only declared fields and compare enum cases by type and name. No implicit conversion. A well-typed call sees only the fresh parameter environment. No user expression can observe the evaluator's budget.

## Feature invocation

Define `first(L,ρ)` as the first false label in ascending ASCII name order, or none. Stop at the first false clause. Keep the reached labels for diagnostics. A reference feature produces a pair. A relation can only be checked given a pair. For valid system C and state s, write `C,s ⊢ f(x) ⇓ (outcome, successor)` for model execution and `C,s ⊢ f(x) with (y,t) ⇓ judgment` for observation checking in either mode.

| Priority | Test or computation | On failure |
| --- | --- | --- |
| 1 | Check the feature and exact request shape, then all carriers, then membership in parameter-name order | Unknown feature, missing or extra fields or wrong carriers give InvalidRequest. A correctly typed integer outside its interval gives OutOfDomain(field). |
| 2 | Bind `pre = s`. Evaluate `first(A_f,(s,x))` | AssumptionFailed(label). No assurance under that environment. |
| 3 | Evaluate `first(P_f,(s,x))` | PreconditionFailed(label). The request is excluded. |
| 4 | For a model evaluate next fields by name, copying framed fields, then any result, using the same pre-state. For an observation obtain the supplied candidate. | A relation cannot be executed without a candidate. Missing observation evidence leaves the judgment incomplete. |
| 5 | Check complete candidate shape and carriers, then successor domains by field and the result domain | Known wrong provider shape gives Violation(shape, target). Out-of-range values give Violation(range, target). A binding or decoding gap gives no provider verdict. |
| 6 | Check unchanged fields by name. For observation of a model also compare with its equations, next fields by name then result. | Violation(frame, field) or Violation(model, target) |
| 7 | Bind `post = t` and any `result = y`. Evaluate `first(Q_f,(s,x,y,t))` | Violation(ensures, label) |
| 8 | Evaluate `first(W,(s,t))` | Violation(step, label) |
| 9 | Evaluate `first(V,t)` on the candidate | Violation(invariant, label) |
| 10 | Accept the pair | Model execution returns `Ok(y)` and successor `t` together. Observation checking records conformance for this step. |

During model execution each completed failure returns the prior abstract state `s` and no successful payload. A diagnostic may retain the rejected candidate. No partial assignment is visible. A failure in observed software does not guarantee rollback. Compare the actual state before resuming a trace. If evidence is missing or a tool stops early, record an incomplete judgment with no inferred successor. This is distinct from an observed false assumption.

With conditions for earlier phases understood, the reference execution rules are

```text
D_f(s,x)    B_f(s,x)=(y,t)    G_f(s,x,y,t)
───────────────────────────────────────────
C,s ⊢ f(x) ⇓ (Ok(y),t)

D_f(s,x)    B_f(s,x)=(y,t)    first provider failure = k
────────────────────────────────────────────────────────
C,s ⊢ f(x) ⇓ (Violation(k),s)
```

Observation conformance on an admitted request is exactly `T_f(s,x,y,t) ∧ G_f(s,x,y,t)` for the supplied pair. A false assumption or precondition classifies an exclusion, never evidence that the provider conformed. An observed mutation on exclusion contradicts an exact model replay promising no change. Report that discrepancy separately from the excluded provider claim. A [clean observed exclusion](EVIDENCE_AND_RECEIPTS.md) preserves continuity without increasing the conforming count. A behavioral contract makes no provider promise beyond admission unless denial is modeled as an admitted outcome.

Determinism applies to model execution and to judging a fixed observation. Relations may admit several responses. Atomicity follows from installing only a successful tuple. Phase 9 preserves the state invariant on accepted steps. The substantive question is whether an admitted calculation or implementation can fail phases 5–9. Counting successes alone cannot answer it.

## Trace and disagreement examples

- Counter initialized to 0 with maximum 2. Requests `inc(), inc(), inc()` give `Ok(()), Ok(()), PreconditionFailed(room)` and states `0, 1, 2, 2`. Removing the guard exposes `Violation(range,n)` on the third attempt. This change must be visible to a checker.
- Two fields with equations `next a = pre.b` and `next b = pre.a` take `(1,2)` to `(2,1)` in either textual order. A sequential reading that gives `(2,2)` disagrees.
- When `ensures z` and `ensures a` are false and the proposed state also violates its invariant, report `ensures.a` if all ranges fit. If an assumption failed earlier, no provider property was reached.
- A policy output of `false` on an unauthorized request is `Ok(false)` when denial is promised. Encoding authorization as an admission premise could remove that very case from the guarantee.

**Open.** The source order of static diagnostics, concrete encoding for invalid observations and preservation of full traces across optimizations remain review questions. First failed runtime clause and absence of payload are proposed observables.
