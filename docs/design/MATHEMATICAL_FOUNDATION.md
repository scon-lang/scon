# Mathematical foundation

**Proposed model for review.** The definitions below precede notation. The [Phase 1 formalization](../../conformance/foundation/README.md) isolates the checked results for elaborated steps. Composition, refinement and implementation satisfaction remain proposals. The [current pure-call drafts](../../spec/README.md) keep their own semantics.

## What a contract denotes

A system is an observable boundary with a set of states and labeled steps. A component is a system viewed through an interface. A feature is one named operation at that boundary. An environment chooses which operation to request and supplies its inputs. The model prescribes no storage layout, scheduler or network.

Write a contract as `C = (S, I, V, W, F, (X_f, Y_f, A_f, P_f, U_f, M_f, Q_f) for f ∈ F)`.

| Symbol | Meaning |
| --- | --- |
| `S = ∏ D_j` | Product of declared state domains. The empty product contains one state `()`. |
| `I ⊆ S` | Allowed initial states. Recommend one explicit tuple in v0.1. |
| `V : S → Bool` | Conjunction of named state invariants. It must hold initially and after every accepted step. |
| `W : S × S → Bool` | Step invariants shared by all admitted features. There is no check of W on initialization alone. |
| `F` | Finite set of distinct public feature names, with at least one feature. |
| `X_f, Y_f` | Product of input domains and result domain. An absent result has the singleton domain `Unit`. |
| `A_f(s,x)` | Environmental assumptions. They may inspect pre-state and supplied inputs. |
| `P_f(s,x)` | Caller preconditions, including enabling conditions on current state. |
| `U_f` | Fields explicitly framed as unchanged. Let `Frame_f(s,t)` require equality on each such field. |
| `M_f` | Either a reference model with simultaneous equations B, or a behavioral relation with no evaluator for choosing a response. |
| `Q_f(s,x,y,t)` | Named postconditions owed for this request. Together with bounds and invariant preservation they form the provider guarantee. |

Each predicate family is a conjunction, with empty conjunction true. Retain individual labels even if their formulas coincide. Diagnostic order belongs to [operational semantics](FORMAL_SEMANTICS.md).

## Who supplies the candidate?

For a **reference model**, `B_f(s,x)` determines one raw pair `(y,t)`, including copies of unchanged fields. Its graph is `T_f(s,x,y,t) ≜ (y,t) = B_f(s,x)`. Raw candidates use carriers such as mathematical integers so an out-of-range result remains observable.

For a **behavioral relation**, the specification supplies no choice function. Let `T_f` be unrestricted on raw pairs at the contract boundary. An observer supplies a concrete pair. An implementation being verified separately supplies a relation `K_f` of possible responses. Neither candidate source may filter out a violation before checking. A response meeting the contract need not match another conforming response.

```text
D_f(s,x)        ≜ s ∈ S ∧ V(s) ∧ x ∈ X_f ∧ A_f(s,x) ∧ P_f(s,x)
Fits_f(y,t)     ≜ (y,t) ∈ Y_f × S
G_f(s,x,y,t)    ≜ Fits_f(y,t) ∧ Frame_f(s,t) ∧ Q_f(s,x,y,t) ∧ W(s,t) ∧ V(t)
Step_f(s,x,y,t) ≜ D_f(s,x) ∧ T_f(s,x,y,t) ∧ G_f(s,x,y,t)
```

Use the [ordered checks](FORMAL_SEMANTICS.md) for diagnostics. The separation is essential. An invalid calculated step remains a witness even when it cannot enter `Step`. Checking only members of `Step` against G would be circular.

## Obligations and reachability

1. **Initialization.** `I ≠ ∅` and every `s ∈ I` satisfies `V`. Check initializer bounds before constructing `I`.
2. **Reference safety.** For each admitted pair the model determines a unique candidate, and that candidate must satisfy G. Uniqueness follows from total expressions, acyclic definitions and complete frames. The guarantee still needs verification.
3. **Relational feasibility and implementation safety.** For each admitted pair require `∃ y,t. G_f(s,x,y,t)`. Separately require an implementation to respond and every pair it can produce to satisfy `T_f ∧ G_f`. Formally, require nonempty `K_f(s,x)` and `∀(y,t) ∈ K_f(s,x). T_f(s,x,y,t) ∧ G_f(s,x,y,t)`. Nonempty possible responses alone do not exclude divergence. Total response requires independent progress evidence. Checking one observation establishes membership only.
4. **Non-vacuity.** Provide an initial witness and, separately, a reachable admitted request for each advertised feature. Distinguish absence of a witness from an actual violation. An intentional terminal state need not enable a feature.
5. **Composition.** Discharge each internal assumption and precondition from upstream facts before using the corresponding guarantee. Check initialization and preservation of any invariant spanning components.

For valid initialization, let `R₀ = I` and `Rₙ₊₁ = Rₙ ∪ {t | ∃s ∈ Rₙ, f,x,y. Step_f(s,x,y,t)}`. Reachable states are the union over all finite n. For reference safety inspect every admitted calculation, including failures. For a relational contract explore all allowed successors and test existence at each admitted request. A disallowed possibility becomes a conformance failure when produced by the implementation. A single witness per request cannot establish safety of all possible continuations. A trace is a finite sequence starting in `I` with each successful step linked to its predecessor. In a live observation trace, an excluded request can link adjacent admitted steps only with a matching exclusion response and observed stasis. Projecting away those records preserves the admitted state sequence. Retain every excluded index for coverage. A violation ends a conforming trace at its failing attempt.

Reference-model preservation on all invariant states is sufficient for reachable safety by induction on trace length. The converse fails. Suppose `n ∈ [0,2]` starts at zero and a feature leaves zero unchanged but returns next value 3 from state 2. With invariant true, an inductive check fails at 2. Reachability from zero never visits 2. Label the former a failed inductive obligation, without claiming a reachable defect. A stronger invariant `n = 0` can close the induction if independently established.

### Exact obligations for the proposed induction check

For a reference feature let `SafeAt(s)` mean that for each admitted request at s the calculated pair satisfies G. Reference safety is `∀s ∈ R. SafeAt(s)`. An induction certificate J must establish all of the following.

- `I ⊆ J ⊆ S` and `J ⇒ V`.
- For every `s ∈ J` and admitted request, the **raw** pair satisfies G and its successor belongs to J.

The expected conclusion is `R ⊆ J` and `∀s ∈ R. SafeAt(s)`. Restricting the second premise to accepted steps proves too little. As a negative control, change the example above to return 3 **from zero**. No step succeeds from the start in this variant. Closure of accepted steps under `n = 0` still holds vacuously, while `SafeAt(0)` is false. The positive counterexample refutes necessity of induction with `J = V` over the whole domain, not the existence of a stronger inductive set.

### Worked transfer

Let balances `a,b ∈ [0,10]` start at `(10,0)` with invariant `a+b=10`. For `m ∈ [1,10]` require `m ≤ a`. The proposed candidate is `(a−m,b+m)`. Since `0 ≤ m ≤ a` and `b+m ≤ b+a = 10`, both balances fit. Their sum is `a−m+b+m = a+b`. This is a paper argument about exact integers and one atomic boundary. It does not establish atomicity of two database writes. Replacing the credit with `b+m−1` violates conservation on the first transfer of one.

### Worked behavioral relation

A scheduler for pending count `p ∈ [0,10]` can promise a grant `y` with `1 ≤ y ≤ p` and `t.pending = p − y` whenever `p > 0`. From 4, grants 1 and 4 both conform with successors 3 and 0 respectively. Grant 5 violates the contract. A strategy choosing one always witnesses feasibility for positive p. It says nothing about an implementation choosing five. Requiring both `y > p` and `y ≤ p` instead makes the contract infeasible for every admitted request.

## Composition and refinement

In v0.1 use conjunction for named claims, shared local pure definitions for reuse and feature choice for a single state owner. Conjoining guarantees strengthens the obligation. Conjoining assumptions weakens the promise by narrowing admission. Report both changes explicitly.

For a future product `C₁ ⊗ C₂` take disjoint state, product initialization intersected with a coupling predicate `K`, and invariant `V₁ ∧ V₂ ∧ K`. Require nonempty compatible initialization. A private step frames the other state. A synchronized step uses explicit input and output wiring and one joint commit. For a feed-forward wire `x₂ = w(y₁,x)`, prove that external premises imply component 1 admission, then that every permitted result of 1 implies component 2 admission. Prove both guarantees and preservation of `K` before exposing a joint result. Reject algebraic cycles without an independent fixed-point semantics. Hide no failure behind an external exclusion.

For example, a producer promising `0 ≤ y ≤ 10` cannot justify a consumer requiring `y < 10`. A witness at 10 refutes the interface implication. Testing only a producer result of 9 cannot discharge it.

Let candidate `C'` refine specification `C` via a relation `H(s',s)` on concrete and abstract states, with matching feature labels and value domains. For safety refinement require the following.

- Every candidate initial state relates to some specification initial state. Both systems have well-formed starts.
- On related reachable states, each abstractly admitted input is also admitted by the candidate. In particular, no stronger environment or caller obligation may be imposed for these requests.
- For every such request the candidate responds, and each candidate response matches an allowed abstract step with equal observable output and related successor states. A failed guarantee cannot count as matching.
- If rejection reasons or exclusions are part of the observed interface, require matching status, absence of output and state preservation on those requests too. The recommended exact replay relation additionally preserves failed labels and order. This stricter relation can forbid broadening admission.

These are sufficient forward simulation conditions for finite traces. A candidate that always refuses would fail progress even if its successful trace set were empty. Refinement with hidden internal steps, divergent implementations or time requires additional definitions.

## Specification, implementation and evidence

A specification defines allowed observations. An implementation has its own states, input decoding, effects and failure modes. A binding maps implementation inputs, outputs and state to contract values, including units and observation instants. Satisfaction requires initialization, matching responses and simulation under that binding. Evidence is an artifact supporting a particular quantified claim about a model or implementation. A model proof alone supplies no binding. See [verification](VERIFICATION_MODEL.md).

## Limits and possible extensions

The proposed state and request spaces are finite. A terminating evaluator and visited-state search decide reachability and safety in principle. The product of field cardinalities can make this infeasible. Unbounded trace length alone need not defeat finite-state safety checking. Allowing two unbounded counters with increment, decrement and zero tests can encode an [undecidable halting problem](https://drops.dagstuhl.de/entities/document/10.4230/LIPIcs.FSCD.2022.16). A failed proof search never supplies a disproof.

| Later extension | Semantic work required before adding syntax |
| --- | --- |
| Temporal | Define infinite behaviors, stuttering, terminal traces and fairness. “Eventually served” needs more than preservation of queue bounds. |
| Concurrent and distributed | Choose interleaving or partial orders, synchronization, ownership, communication failures and an observable atomicity criterion. Model conflicting arrivals explicitly. |
| Continuous | Add time domains, dimensions, measurement error and trajectories. Prove a bound throughout an interval or state that only samples were checked. |
| Hybrid | Combine discrete modes with flows, guards, resets and a policy for infinitely many steps in finite time. Restrict dynamics before promising decidability. [Henzinger et al.](https://ecommons.cornell.edu/entities/publication/1d3a3aff-ca63-4895-a309-708a713aebc2) exhibit how reachability depends on these restrictions. |

Each extension needs a new version or profile with preservation rules for the finite core.
