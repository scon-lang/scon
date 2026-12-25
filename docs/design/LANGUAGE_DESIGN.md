# Language design review

**Recommendation for discussion.** Start with finite contracts with deterministic reference models and relational observation checks for discrete decisions and atomic steps. Review meaning, failure cases and evidence before approving a grammar. [Review summary and decision list](../../proposals/0002-language-foundation.md) · [Principles](../../PHILOSOPHY.md) · [Audit](EXISTING_ARCHITECTURE_AUDIT.md).

## Why a language?

The current discount contract already has a precise answer at 10,001 cents. A rewrite that changed the answer by one cent would be a semantic regression however attractive the notation. JSON carries the expression tree faithfully. It also makes a reviewer reconstruct scope, operand roles and the difference between the expression and an independent expectation from nested arrays.

Native source should make three questions easy to answer side by side. When can the system act? What result and state change does it declare? What independent property could expose a wrong answer? The language should remain useful when the first compiler and prover have disappeared.

A queue illustrates the proposed increment in expressive power. The current [batch limit](../../examples/systems/batch-limit.scon) computes a number. A system contract can also say that a queue of 257 becomes a queue of 1 and that the difference equals the reported batch. A caller can then challenge an implementation that returns 256 but leaves 257 queued. Concurrency still needs an observation order.

## Choices informed by other designs

The middle column summarizes the referenced design. The final column is a judgment for SCON. These sources inform the proposal and have no authority over the existing drafts.

| Reference | Useful design decision | Trade-off and recommendation |
| --- | --- | --- |
| [Go design rationale](https://go.dev/talks/2012/splash.article) | A small vocabulary, consistently formatted source and simple composition lower review cost across teams. | Prefer orthogonal declarations with one meaning each. Explicit frames add lines, but reveal forgotten state. Avoid importing imperative control flow. |
| SQL through the [PostgreSQL planner](https://www.postgresql.org/docs/current/planner-optimizer.html) and [logical operators](https://www.postgresql.org/docs/current/functions-logical.html) | One declared query can admit many execution plans. SQL also illustrates three-valued logic with null. | Leave internal plans open while fixing observable denial and failed-clause order. Keep missing evidence outside Boolean logic to avoid silently losing a case. |
| [Rust ownership](https://doc.rust-lang.org/book/ch04-01-what-is-ownership.html) | Static rules can prevent a class of invalid behavior before execution. | Use static scope and frame rules to prevent a post-state read while constructing that state. Memory ownership and borrowing would burden an immutable value model. |
| [Haskell 2010](https://www.haskell.org/onlinereport/haskell2010/haskellch1.html) and [expression semantics](https://www.haskell.org/onlinereport/haskell2010/haskellch3.html) | Pure functions support equational reasoning. Non-strict evaluation also admits partial values and nontermination. | Keep pure definitions. Specify exactly which branches run and require acyclic first-order definitions. This sacrifices recursive data processing. |
| [TLA+ in Specifying Systems](https://lamport.azurewebsites.net/tla/book-02-08-08.pdf), chapters 2, 3 and 8 | Initial predicates and next-state actions describe behavior. Fairness and liveness add separate assumptions and obligations. | Adopt explicit states and steps. A deterministic graph simplifies replay but cannot express every permitted interleaving. Defer temporal claims. |
| [Alloy language reference](https://alloytools.org/spec.html) | Relations, facts and scoped checks help find small counterexamples. | Use finite witnesses and publish bounds. A user-selected search scope may miss larger structures. In v0.1 distinguish declared finite domains from a tool's smaller search budget. |
| [Dafny reference](https://dafny.org/dafny/DafnyRef/DafnyRef) | Preconditions, postconditions and frame specifications clarify caller and provider responsibilities. | Keep named clauses. Require complete successor equations instead of heap effects and method bodies. This gives up in-language implementation verification. |
| [Lean 4 elaboration and kernel](https://lean-lang.org/doc/reference/latest/Elaboration-and-Compilation/) | Rich surface terms elaborate to a smaller core whose proofs can be checked separately. | Keep an inspectable semantic model and precise theorem statements. Frontend fidelity still needs justification. Tactics and proof search stay outside portable contracts. |
| [CUE specification](https://cuelang.org/docs/reference/spec/) | Unification combines compatible constraints by finding a greatest lower bound. Conflicts are explicit. | Conjoin claims and detect empty admission. Conjunction alone can leave several solutions or none. Use equations to supply a unique candidate and never infer a default from a conflict. |
| [CEL overview](https://cel.dev/overview/cel-overview) | Portable embedded expressions can be checked once and evaluated many times with explicit inputs. | Keep a closed operator set. Host-provided extensions would require independent semantics and resource limits. A single expression cannot by itself describe a system trace. |
| [Protocol Buffers language guide](https://protobuf.dev/programming-guides/proto3/) | Stable field numbers and reservations protect serialized identity across evolution. | Keep versioned meanings and retire identifiers deliberately. A wire-compatible change can still reverse a guarantee. Unknown semantic clauses must block acceptance. |
| [TypeSpec models](https://typespec.io/docs/language-basics/models/) | Named models and property composition make structured interfaces concise. | Use named declarations and localized errors. Inheritance, spreads and implicit overrides would complicate attribution of obligations. Shape alone cannot specify a transition. |
| [JSON, RFC 8259](https://www.rfc-editor.org/rfc/rfc8259) | A small portable value grammar supports widely available tools. Duplicate names and number interoperability need care. | Retain strict JSON interchange and exact numeric encodings for existing profiles. Nested operator arrays make state references and precedence laborious to audit. |
| [YAML 1.2.2](https://yaml.org/spec/1.2.2/) | Layout can make a data hierarchy clear. Tags, aliases and scalar resolution add interpretation rules. | Test indentation without adopting implicit scalar conversion, aliases or multiple representations of a single construct. Layout errors can move a promise to another owner. |
| [JSON Schema validation](https://json-schema.org/draft/2020-12/json-schema-validation) | Declarative assertions describe instance structure and many local constraints. | Keep structural checks at interchange boundaries. They cannot recover overwritten duplicate keys or independently establish the behavior of every admitted transition. |

## Scope decision

| Candidate scope | What it buys | What it costs |
| --- | --- | --- |
| Pure calls only | Best direct reuse of current tooling | Cannot say that a transfer updates both balances or that the next operation observes the result |
| **Finite steps with two modes** | Executable reference decisions, explicit updates and observational checks of permitted alternatives | Separate model safety, feasibility and implementation evidence. State products can be large. |
| General temporal behaviors | Protocols, scheduling and liveness | Requires trace conventions and fairness assumptions |

Choose the middle scope. Start exploration with deterministic models. For behavioral relations, prioritize checking an observed step. Decline unsupported feasibility or whole-system claims explicitly.

### Smallest coherent v0.1

- One system per unit. A finite product of Booleans, bounded integers, closed enums and flat records, closed initializers and at least one named feature. Empty state and empty input each have one value.
- Named environmental assumptions and caller requirements, explicit frames, model equations or relational claims, optional result, named postconditions, step and state invariants. A guarantee is derived from these promises. See [contract model](CONTRACT_MODEL.md).
- Exact integer expressions with constant multipliers and positive literal floor divisors, Boolean connectives, comparisons, conditional choice and closed acyclic pure rules. Reuse a rule with explicit arguments. No module system is required for this slice. See [types](TYPE_SYSTEM.md).
- A written [mathematical interpretation](MATHEMATICAL_FOUNDATION.md), deterministic [one-step semantics](FORMAL_SEMANTICS.md), an independently reviewable [verification strategy](VERIFICATION_MODEL.md) using finite exploration and symbolic obligations over QF_LIA after finite-type encoding and reproducible positive and negative examples.
- A dialect-independent IR and a proposed [content identity and trace receipt model](EVIDENCE_AND_RECEIPTS.md) for evidence review. No new protocol operations.
- One native notation selected after the [comparison](SYNTAX_ALTERNATIVES.md). Keep JSON drafts and historical evidence accessible through the [frontend plan](FRONTEND_MIGRATION.md).

**Outside this profile.** No general-purpose statements, user-defined effects, arbitrary loops, recursion, dynamic dispatch, host extensions or ambient time. Defer general collections, quantifiers, decimal and physical-unit design, native imports, automated synthesis of relational choices, concurrency, real time, distributed proofs, advanced robotics and deployed-binary verification. Existing typed profiles keep their capabilities. A new target, protocol or hosted service is unnecessary to evaluate the language design.

## Review criteria

A reviewer should be able to predict the result of each boundary request, identify who owes a failed clause and explain the difference between an unreachable state and a counterexample. An independent author should be able to derive the same model candidate or judge the same observed pair, including first failure without the Go code. An agent should be able to propose a contract as inert data, with no authority to execute code or approve its own assumptions. If two authors disagree about an outcome, resolve the written semantics before standardizing surface syntax.
