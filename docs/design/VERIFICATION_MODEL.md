# Verification and evidence model

**Proposed discipline for native contracts.** Existing statuses below retain the meanings documented in [Reading SCON evidence](../trust.md). The proposed checks are obligations for review. This document contains no new verdict, checked theorem or generated evidence.

## Ask a precise question

| Claim | Required evidence | What remains open |
| --- | --- | --- |
| The document is well formed | Versioned decoding, binding, complete type and phase checks | Initialization, admission and provider behavior |
| This request or trace conforms | Initial or supplied state, exact inputs, outcomes, transitions, reached labels and binding | Other traces and completeness of the policy |
| Reachable behavior is safe | Full exploration to a fixed point or a justified induction argument over the model | Deployment, unmodeled environment, liveness |
| A formula follows | Checker-accepted theorem with exact statement, definitions, premises, axiom dependencies and artifact identifiers | Whether the formal statement captures intent |
| A lowering preserves semantics | Source and target models, matched artifact and proof or explicitly bounded comparison of observables | Other passes and source decoding unless independently covered |
| An implementation conforms | An explicit abstraction and binding, evidence covering initial states and transitions or a precisely limited set of observations | Any unexamined states, builds, environment assumptions or external behavior |

### Proposed finite verification procedure for reference models

1. Check the full unit and initialization, including invariants. Report malformed declarations separately from a computed invalid initial state.
2. Begin a FIFO work list at the initial tuple. For every distinct state, visit features by ASCII name and input products by ascending parameter name, last varying fastest. Use false before true, integers in increasing order, enum cases by ASCII name and records by ascending field names with the last varying fastest. A nullary feature has one input. Save a predecessor and request on first discovery.
3. Count every request. Record the first failed assumption or requirement as a distinct exclusion. For every admitted request, compute the raw successor and output, then check membership, frame, postconditions, step invariants and successor invariants in [phase order](FORMAL_SEMANTICS.md). Retain a failing prefix and the proposed value for diagnosis. Enqueue each successful successor only once. Check self-loops too.
4. Stop on the first concrete violation, reporting the replayable prefix. A complete reachable-safety result requires frontier exhaustion. A truncated queue, missing successor, timeout, failed worker or incomplete artifact leaves the search incomplete. A prefix with no observed defect cannot be promoted to full coverage.
5. Report feature witnesses, exclusion causes, states discovered and expanded, candidate counts and clause coverage. A feature with zero reachable admissions leaves its usefulness unestablished. Recommend withholding an overall success label even when the conditional safety formula is vacuously true. A terminal state alone is not a failure. A requirement for continuing availability would need its own obligation.

The procedure explores at most `|S| × Σ_f |X_f|` requests after initialization. Every finite reachable state is eventually expanded by induction on shortest prefix length, assuming sufficient resources. A shortest prefix to a failed step is available because states are first discovered in breadth-first order. This reasoning relies on all step-relevant information being in the state and request.

An alternative proof can use an auxiliary predicate J. Show `I ⊆ J`, `J ⇒ V`, and for all states in J and admitted requests the raw candidate fits, preserves its frame, satisfies all postconditions and W, and again lies in J. Check admission witnesses separately. A failed inductive step may involve an unreachable state. See the [counterexample to the converse](MATHEMATICAL_FOUNDATION.md). No proof obligation can be silently replaced with a test.

## Symbolic obligations and their limits

Target **quantifier-free linear integer arithmetic (QF_LIA) plus finite source types** for individual Core obligations. This choice leaves the solver open and limits the claim to the encoded obligations. The [SMT-LIB logic definition](https://smt-lib.org/logics-all.shtml) constrains the emitted terms.

- Inline acyclic rules with fresh bindings. Represent a record by its fields, an enum of size n by an integer tag in [0,n−1] with a fixed case map, and a Boolean by a Boolean. Retain carrier and nominal checks before lowering. Encode conditional values by typed conditionals. Rewrite products so one operand is a numeral and the other a variable, introducing fresh definitions as needed.
- Replace each `div_floor(a,d)` by a fresh integer q constrained by `d*q ≤ a ∧ a < d*q + d` for literal `d > 0`. Existence and uniqueness rely on mathematical floor, including for negative a. Keep these defining constraints outside the negation of the property. No variable-by-variable product or raw solver division is necessary.
- For a proposed inductive set J look for `I(s) ∧ ¬J(s)` and `J(s) ∧ ¬V(s)`. Then ask whether `J(s) ∧ D_f(s,x) ∧ T_f(s,x,y,t) ∧ ¬(G_f(s,x,y,t) ∧ J(t))` has a model for each reference feature. Encode out-of-range raw arithmetic explicitly. Constraining t or y to the declared bounds before negating G could hide overflow. Check non-vacuity separately.
- Replay satisfying assignments in the evaluator. A failed induction hypothesis can be unreachable. A bounded search through k steps can witness a failure, but absence through k leaves longer traces open. Consider k-induction with a base and inductive step, or IC3/PDR with a checkable inductive invariant. [Kind 2](https://kind.cs.uiowa.edu/docs/main/user/) illustrates these complementary techniques. Lean's [omega tactic](https://lean-lang.org/doc/reference/latest/Tactic-Proofs/Tactic-Reference/) is another candidate for arithmetic subgoals. No performance or tactic-completeness claim is assumed.
- Record encoding, solver version, limits and artifacts. An SMT unsatisfiability result relies on the solver and encoding unless a suitable certificate is independently checked. Keep solver-unknown, timeout and missing certificates explicit. A generated query or tactic invocation carries no theorem credit.

For balances in [0,N] and amounts in [1,N], the naive Cartesian request count is `(N+1)²N`. Conservation reduces reachable states to N+1 for the one-way transfer, leaving `(N+1)N` visits including excluded amounts. At N = 1,000,000 even the reduced count exceeds a trillion. An inductive symbolic check can instead ask whether `a+b=N ∧ 1≤m≤a ∧ a,b∈[0,N]` permits a negative debit, an excessive credit or a changed total. The paper argument excludes all three. Runtime depends on the encoding and tools.

### Relational checks

Given a concrete response and successor, check membership directly. A full relation has a separate feasibility question `∀s,x. D ⇒ ∃y,t. G`. This has quantifier alternation in general. A fixed request admits a quantifier-free witness query. Across the domain use finite expansion, a verified witness function or an explicitly justified stronger method. Checking a witness strategy alone cannot establish safety of every implementation. To explore the relationship across steps include every legal successor and account for the additional response and state factors. A model-only search must decline a mixed system if it cannot do this. Never silently choose the first response.

## Expected review vectors

These are paper predictions for the [six examples](SYNTAX_ALTERNATIVES.md) under complete exploration. The [Phase 1 fixture checker](../../conformance/foundation/README.md) compares independent calculations with these counts.

| System | Reachable states | Requests visited | Admitted | Excluded | Independent control |
| --- | ---: | ---: | ---: | ---: | --- |
| Counter | 3 | 3 | 2 | 1 | Remove `room`. Third increment exceeds the range. |
| Transfer | 11 | 110 | 55 | 55 | Credit one less. The first transfer of 1 fails `credit` before `total`. |
| Risk | 1 | 110 | 110 | 0 | Change the equation's cap to 11. (1,10) passes the new equation and violates `cap`. |
| Access | 1 | 4 | 4 | 0 | Replace conjunction with disjunction. (false,true) violates `private`. |
| Door | 2 | 4 | 2 | 2 | Drop the next equation from `close`. Reject before exploration. |
| Robot | 1 | 8 | 4 | 4 | Ignore `clear`. A fresh blocked request for motion violates `interlock`. |

For Transfer, every balance `a = 0…10` is reachable by zero or one transfer from 10. Each such state admits exactly a requests. The sum is 55. For Risk, 55 decisions are true, yet all 110 requests are admitted. False output and exclusion have different counts. Also test an always-false assumption, an invalid initializer, a zero search budget, a mutated property label and missing observation data.

### Empty-frame relational vector

Use a stateless router with a closed enum `Route { East, West }`, a Boolean parameter `westReady`, result type `Route` and one claim `ensures available: result == Route.West => westReady`. No state declarations, equations, assumptions or requirements. Both frame sets are empty. The sole pre-state and every valid observed post-state are `()`. There is no default response.

| Input | Observed result | Observed successor | Expected judgment |
| --- | --- | --- | --- |
| false | East | () | Conforms |
| false | West | () | Violates ensures.available |
| true | East | () | Conforms |
| true | West | () | Conforms |
| true | missing observation | () | Incomplete |
| true | East | missing observation | Incomplete |

The complete candidate set has four typed pairs across two requests. Both requests are feasible and three pairs conform. Missing telemetry is outside this count. Distinguish an observed empty state from an absent observation. Choosing East on every request witnesses feasibility but cannot rule out a bad West response by an implementation.

## Evidence record and interpretation

The [companion proposal](EVIDENCE_AND_RECEIPTS.md) defines a candidate evidence algebra and trace protocol. A future record should bind the claim and method to original bytes and transitive pins, semantic version and profile, frontend and IR identities, input and state bindings, assumptions, environment, limits, checker versions and evidence files. Include explicit scope, named obligations, coverage and exclusions, completion reason, source locations, first failure and replay inputs. Record whether an assumption was supplied, tested on observations or independently established. Keep raw sensitive traces local and share only authorized fixtures.

Distinguish invalid specification, malformed request, out of domain, failed premise, observed violation, unsupported method, incomplete search, open proof, checked theorem and exhaustive finite check. A missing result cannot discharge an obligation. Keep separate entries for verification methods. A summary cannot erase contradictions. If a counterexample and a proof appear to cover the same statement, preserve both, compare identities, premises and bindings and leave the combined claim unresolved pending investigation.

Current `TYPECHECKED` includes examples. `EXHAUSTIVE_PASS` is relative to the reported finite scope. `UNPROVED` leaves a goal open. `PROVED` concerns the named checked theorem. `ALL_CHECKED` concerns the generated set within one scope. `IR_MISMATCH` can mean structural inequality alone. See the [audit](EXISTING_ARCHITECTURE_AUDIT.md) for the faulty discount, including the difference between checked translation and policy failure.

## Native checker results

- `verify` explores reachable states. Exhaustion requires an admission for every feature. State or request limits leave the result incomplete.
- `emit-smt` separates independent obligations with SMT-LIB resets. `verify-smt` checks each obligation in isolation. It checks the closed initialization result against the evaluator for both satisfiable and unsatisfiable answers. It requests values only after a satisfiable answer, requires a second consistent answer and replays complete source assignments in the evaluator. The empty tuple is valid for a stateless, nullary request. Solver errors, missing values, malformed output and unconfirmed witnesses cannot establish success. `SymbolicUnsat` concerns induction under the declared invariant with separate invariant-state admission witnesses. A counterexample to induction may be unreachable.
- `emit-lean` generates obligations. `prove-lean` requires Lean 4.19.0, strict warnings and exactly one permitted axiom report per theorem. A successful process with missing, unexpected or duplicate reports leaves the result Incomplete and the obligations at Generated. A separate evaluator search must find a reachable admission for each feature within 4,096 states and 10,000 requests. A conditional theorem may be proved while overall coverage remains `Incomplete`. `Checked` concerns the generated model and the reported admissions. Translation correctness and deployment correspondence remain separate obligations.
- Reference-model verification declines behavioral relations. The [replay profile](EVIDENCE_AND_RECEIPTS.md#native-replay-profile) checks supplied observations for either feature mode.

## Trusted computing base by conclusion

- **All conclusions** depend on policy adequacy, units, authority over input facts and the chosen observation boundary. These are review assumptions. Pinning bytes gives identity without establishing authority.
- **Enumeration** relies on decoding, elaboration, expression evaluation, successor and input enumeration, visited-state equality, resource handling and the report writer. Independent readers and adversarial controls can find disagreement.
- **Theorem checking** relies on the kernel, accepted foundations, installed checker and integrity of the checked statement. For a claim about source also justify decoding and reification. Tactic success messages cannot replace kernel checking. A faulty generator may prove the wrong proposition.
- **Translation and execution** additionally rely on the target semantics, artifact matching and, for execution, compilers, runtimes, drivers, OS and hardware. Proof of a decoded stack program does not cover a deployed binary.
- **Implementation satisfaction** further requires a reviewed mapping of real state, atomicity, input provenance and actual responses. A test harness observing only the return value cannot establish a state invariant over hidden balances.

**Open.** Agree on minimum witness requirements and the granularity of coverage before assigning new status strings. Binary correspondence, physical assurance and distributed verification remain outside v0.1.
