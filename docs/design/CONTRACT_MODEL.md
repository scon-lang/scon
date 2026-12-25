# Contract model

**Proposed for discussion.** See the [mathematical model](MATHEMATICAL_FOUNDATION.md) for quantifiers and the [syntax study](SYNTAX_ALTERNATIVES.md) for full alternatives. The terms below give each construct one job. Native and Draft 3 invariants have different scopes.

## Vocabulary and responsibilities

A and B use the same clause words with different nesting. C has compact mathematical forms. Fragments in this table are schematic.

| Concept | A and B / C | Meaning and interactions | Verification consequence |
| --- | --- | --- | --- |
| System | `system Ledger` / `SYSTEM Ledger` | Owns one state product, local rules and public features. Names are local to one system. | Check initialization, each feature and all shared invariants. |
| Type | `Int[0..10]` / `ℤ[0..10]` | Restricts stored values and request or result ports. `Bool` has two values. | Check expression carriers statically and membership at each boundary. |
| State and start | `state a: Int[0..10] = 10` / `VAR a ∈ ℤ[0..10] ≜ 10` | Declares one persistent abstract field with a closed initializer. | Initial value must fit. Every feature must account for this field. |
| Feature or operation | `feature move(m: Int[1..10])` / `OP move(m ∈ ℤ[1..10])` | One public request label, named inputs and optional result. It is the unit of atomic change. | Check every admitted request. Record reachability per feature. |
| Behavioral contract | `relation feature grant()` / `REL grant()` | Accept externally supplied candidates satisfying the frame and claims. No equation selects a response. | Check observation membership, feasibility and implementation coverage separately. |
| Environment assumption | `assume sample: fresh` / `ENV[sample] fresh` | Predicate on environment inputs and pre-state. It cannot mention a result or future state. | A false observation limits applicability. The environment binding requires independent justification. |
| Precondition | `requires funds: m <= pre.a` / `PRE[funds] m ≤ a` | Caller obligation and enabling guard. May inspect current state. | Count exclusions. At a future internal call the caller owes the premise. |
| Rule | `rule fits(x: Int) -> Bool = x <= 10` / `DEF fits(x ∈ ℤ) → 𝔹 ≜ x ≤ 10` | Local closed pure definition with typed parameters. Useful in equations and claims. | Typecheck once and reject call cycles. It contributes no independent premise. |
| Model transition | `next a = pre.a - m` / `a′ ≜ a - m` | One coordinate of the simultaneous candidate, defined solely by old values and inputs. | Check uniqueness, complete frame, successor range and preservation. |
| Model result | `result = true` / `out ≜ ⊤` | The externally observable component of the candidate. It is defined alongside the next fields. | Check presence, carrier and bounds. Withhold on failure. |
| Frame | `unchanged a, b` / `UNCHANGED a, b` | Preserve named fields. `changes c` / `CHANGES c` permits change in a relation only. | Check complete disjoint coverage and equality on framed observations. Permission to change does not require a difference. |
| Step invariant | `step monotone: pre.n <= post.n` / `STEP[monotone] n ≤ n′` | Relates the two states for every admitted operation. | Check after postconditions and before state invariants. No initialization obligation for a pair. |
| Postcondition | `ensures credit: post.b - pre.b == m` / `POST[credit] b′ - b = m` | Assert a fact about the candidate and its request. Cannot select a result. | A false predicate on an admitted candidate is a counterexample. |
| Invariant | `invariant total: a + b == 10` / `INV[total] a + b = 10` | Predicate on one state, shared by all features. | Check the base case and all admitted steps. |
| Guarantee | Derived in every notation | Conjunction of output and state membership, frame, feature postconditions, step and successor invariants under admission. | Report each clause independently. No second `guarantee` clause to compete with `ensures`. |
| Composition | `fits(held, lots)` / same application, plus multiple named predicates | Substitute pure rule results and conjoin claims. Multiple features act on the same owned state, one request at a time. | Check dependencies, prevent cycles and test joint satisfiability. External component wiring is deferred. |

## Ownership, frames and names

Use one system per source unit for the initial experiment. Type, state, rule and feature names are unique within the system. Inputs and rule formals cannot shadow system declarations. Reserve type and phase words. Require a unique label within a feature across all its predicate phases, and unique invariant labels at system scope. A diagnostic key includes the exact artifact identity, system, optional feature, phase and label or range target. Two features may each have an `opened` clause.

Ordinary `feature` supplies a reference model. The explicit `relation feature` modifier permits a behavioral contract with no choice function. Mixing the two within one feature is invalid. A response of a relation is constrained by the result type and claims. A model also requires agreement with its equations. An external implementation remains a separate artifact in both cases.

Each model field must occur once in `next` or `unchanged`. For a relation, partition fields between `changes` and `unchanged`. No wildcard. A new field forces every feature to account for it. A model's `unchanged n` expands to `next n = pre.n` with the frame obligation retained. Reading a partially computed field is forbidden. For example, `assume ordered: pre.last <= now` attributes monotonic input time to the environment. A separate `step monotone: pre.last <= post.last` constrains the provider across all operations. Neither establishes the accuracy of a clock.

A native invariant only mentions state. The existing `no_invented_tasks` in the [batch rule](../../examples/systems/batch-limit.scon) relates input and output at a call. Its natural native claim would be a postcondition. During legacy replay preserve its **original invariant phase**, label and diagnostic priority. Equivalence of predicate truth alone does not justify moving a label.

## Deciding who owes what

Consider a request to read protected material. Declaring `requires authorized: auth` removes unauthenticated requests from the domain of the promise. If the responsibility is to deny them, accept the request and define a Boolean outcome with a denial postcondition. If the credentials are missing, the observation is incomplete or the request malformed. Do not invent a value. If a service provides `auth`, a separate binding must explain its provenance. The contract cannot authenticate its own inputs.

The same distinction applies to the [queue scenario](../../proposals/0001-system-model.md). A proposed feature could admit `min(depth,256)` for an authorized request, expressed with `if`, and set the successor depth to the difference. From 257 that gives result 256 and depth 1. An unauthorized caller excluded by a requirement leaves 257 and receives no result. A contract requiring explicit denial would instead specify an admitted denial response and an unchanged depth. An arrival during admission has no unique place in this sequential model. Require a recorded order or leave the observation unresolved.

## Composition boundary

Keep pinned, acyclic cross-contract calls in the legacy profiles. For native v0.1 restrict composition to local rules, simultaneous coordinates and conjunction of obligations. No feature can invoke another feature. No namespace inheritance, implicit state sharing, event loop or dynamic discovery is needed. [Product and refinement conditions](MATHEMATICAL_FOUNDATION.md) explain what would be required to compose independently deployed providers.

**Open.** Decide what lint should flag a relation whose claims accept every possible value, or an assumption that rules out all difficult requests. Preserve explicit counterexamples and report uncovered features even when a lint is unavailable.
