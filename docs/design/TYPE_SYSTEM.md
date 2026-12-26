# Type system and expressions

**Proposed native v0.1 profile.** These rules concern a finite discrete model. Existing [Draft 2 types](../../spec/language/draft-2.md) keep their independent wire and interval rules. Candidate spellings use the [brace notation](SYNTAX_ALTERNATIVES.md).

## Domains and carriers

| Surface | Values | Permitted positions |
| --- | --- | --- |
| `Bool` | Exactly `false` and `true` | Field, parameter, result, intermediate, predicate |
| `Int[l..h]` | Mathematical integers `l ≤ n ≤ h`, inclusive, finite signed literal endpoints, `l ≤ h` | Stored state, feature parameters, feature results |
| `Int` | Mathematical integers, arbitrary precision in the semantics | Intermediate values and local rule signatures only |
| `enum Mode { Closed, Open, Locked }` | Finite, nonempty set of distinct qualified cases such as `Mode.Locked` | Nominal type, no ordinal comparisons or numeric casts |
| `record Order { lots: Int[1..10], live: Bool }` | Exact flat product of named scalar domains, including enums | Named type for state, feature ports and expressions. No nested records. |
| No result annotation | Singleton `Unit`, written `()` in the mathematics | Feature with no result equation |

A state or request is an exact product of named fields. No absent keys, subtyping by dropping fields, nulls or defaults. No fields gives one empty tuple. An empty input tuple still represents one possible request. A successful feature returning Unit has a success status and no data payload. It remains distinguishable from a failure.

Erase bounds to get the carrier `|Int[l..h]| = Int` and `|Bool| = Bool`. Only a boundary checks integer membership. Thus `n + 1` can have type Int even when `n` occupies the entire stored interval. Prove it fits the target for each admitted step. This design permits a guarded debit even where today's conservative Draft 2 interval calculation would reject it. It is a deliberate version difference.

An enum or record type is identified by system and declaration name. A record has at least one field. Construct it with `Order { lots = n, live = true }`, naming each field exactly once. Project by `order.lots`. Compare records of the same declaration fieldwise. Carriers erase numeric bounds recursively while retaining nominal identity. Check record bounds at state and feature boundaries in ascending field order. Restrict local rule signatures to scalar carriers in this slice. Enum values compare only within one declaration. Enumerate cases by ASCII case name, independent of source order.

No implicit units. Small integer examples use a separately declared interpretation such as counts of a single indivisible token. The profile cannot check dimensional mistakes. The existing Money and Decimal examples depend on explicit scales and currency tags. Defer native decimal literals, conversion, physical units and rounding until each has exact rules. Floating point and implicit numeric coercions are excluded.

## Static judgments

Let `Γ` map in-scope names to carriers and `Δ` map rule names to ordered carrier signatures. Write `Γ ⊢ e : τ` with `Δ` understood. Check the complete syntax tree including skipped branches. Unbound names, duplicate bindings, shadowing visible values, reserved words, wrong arity and cycles are errors. Parameters within a feature are named and unique. Local rule calls are positional.

| Conditions | Conclusion |
| --- | --- |
| Canonical integer literal, or `true` / `false` | Int, or Bool respectively |
| `Γ(v) = τ` | `v : τ`, including permitted state projections |
| `a,b : Int` | `a + b` and `a - b` have type Int. `a < b`, `a <= b`, `a > b` and `a >= b` have type Bool. |
| `a,b` of the same carrier | `a == b` and `a != b` have type Bool. No chained comparisons. |
| `p,q : Bool` | `not p`, `p and q`, `p or q`, `p => q` and `p <=> q` have type Bool |
| `E` declares case `c` | `E.c : E` |
| Record `R` declares exactly `fᵢ : Dᵢ` and each `eᵢ` has the carrier of `Dᵢ` | `R { fᵢ = eᵢ } : R`, each field supplied once |
| `e : R` and `R` declares `f : D` | `e.f` has the carrier of `D` |
| `a : Int` and `d` is a strictly positive integer literal | `div_floor(a,d) : Int` |
| `a : Int` is not directly a product, `k` is a signed integer literal | `k * a` and `a * k` have type Int |
| `p : Bool` and `a,b : τ` | `if p then a else b : τ` |
| `Δ(r) = (τ₁,…,τₙ) → τ` and each argument has the corresponding type | `r(e₁,…,eₙ) : τ` |

A local `rule` is a closed, first-order pure function of its parameters, literals and other acyclic rules. Its body must have its declared carrier. It cannot capture a feature parameter or state, invoke a feature, perform I/O, read time, mutate data, execute foreign code or recurse. Passing `pre.n` as an explicit argument is allowed in a phase where it is visible. A rule has no separate precondition and must be total. This makes reuse inside predicates safe.

| Context | Available values besides closed rules and literals | Required result |
| --- | --- | --- |
| Initializer | None | Field carrier, plus initialization membership obligation |
| Invariant | Bare state field names interpreted in one state | Bool |
| Step invariant | `pre.field` and `post.field` only | Bool |
| Assumption | Request parameters and `pre.field` | Bool |
| Requirement | Parameters and `pre.field` | Bool |
| Next and result equations | Parameters and `pre.field` | Corresponding carrier |
| Postcondition | Parameters, `pre.field`, `post.field` and `result` if declared | Bool |

Every field appears exactly once in a model's `next` or `unchanged` list, or in a relation's `changes` or `unchanged` list. Only models define result equations, exactly one if a result type is given. Stateless features must return a value. Relations require at least one named postcondition. Models can rely on a state or step invariant instead of repeating their equations as assertions. Report any model with only structural checks. No tautology establishes policy adequacy.

**Future tagged results.** A closed sum such as `Granted(Int[1..10]) | Denied(Reason)` would distinguish an admitted denial from failure without a sentinel. Require explicit tags, total case analysis and access only to the active payload. Define wire compatibility and bounded payload rules before introduction. For now a closed enum works for payload-free decisions.

## Partiality and termination

- Use exact signed addition and subtraction. No wrap, saturation, implicit truncation or machine-dependent overflow. An out-of-range input is excluded at the interface. An out-of-range candidate is a provider violation. Exhaustion of arithmetic resources leaves evaluation incomplete.
- Multiplication requires a literal operand. Reject `2 * 3 * x` and direct nesting such as `2 * (3 * x)` in v0.1. Write `6 * x`. A minus sign may be part of a signed integer literal or denote binary subtraction. Reject unary `-pre.n`. Write `0 - pre.n`. See [canonical operand order](EVIDENCE_AND_RECEIPTS.md). `div_floor(a,d)` returns the unique q with `d*q ≤ a < d*(q+1)`, including negative dividends. Reject zero, negative or computed divisors and variable-by-variable products even in skipped branches. There is no `/` operator. Legacy Draft 1 retains its own nonnegative operand constraints.
- Defer collections, indexing and user quantifiers. Verification quantifies over declared domains externally. A later finite vector extension would need a length bound, proof of index validity, iteration order, empty-domain identities for `all` and `any` and explicit cost accounting.
- No undefined value inhabits Bool or Int. Missing observations are evidence gaps. Model a known negative observation explicitly, e.g. `fresh = false`. An unavailable observation cannot silently become false.
- Expressions are finite trees with no loops. In topological rule order, each rule uses only terminating earlier rules and total primitives. Induction on expression structure gives a single value for every well-typed environment. Expansion may still be expensive. Record resource exhaustion separately from semantic invalidity.

## Boundary examples for independent readers

| Fragment or condition | Expected classification |
| --- | --- |
| `div_floor(-3,2)` and `div_floor(3,2)` | −2 and 1 |
| `x * y` for variables or `div_floor(x,0)` | Static error |
| `Mode.Locked == Color.Locked` | Static error despite matching case names |
| `Int[-2..2]` with input −2 | In domain |
| Same declaration with input 3 | Out of domain |
| `Int[2..1]` or `true + 1` | Static error |
| `if false then missing else 0` | Static error even though the name is never evaluated |
| `if true then 1 else false` | Static error due to unequal branch carriers |
| `pre.n - pre.n` for an integer field | Exact zero under these rules |
| `pre.n + 1` with `n = 2` and destination `Int[0..2]` on an admitted step | Range violation, state preserved |
| `result` on the right side of a next equation | Scope error |
| Two rules calling one another under false guards | Static cycle error |

**Open.** Should a portable interchange profile impose literal-size ceilings? A size limit would need a versioned classification and boundary vectors. Until specified, reader resource limits cannot redefine integer arithmetic.
