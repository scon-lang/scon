# SCON project overview

A system contract is a portable description of observable behavior. The goal is to carry approved intent across languages, deployments and generations of tools. The working drafts describe a pure call. A person still chooses the applicable policy and checks that real inputs and outputs have the declared meaning.

## Architecture today

| Layer | Responsibility | Status |
| --- | --- | --- |
| [spec](spec/README.md) and [schemas](spec/schemas/) | Three independent draft identifiers, a protocol and structural checks | Working drafts |
| [sconjson](internal/sconjson/), [scalar](internal/scalar/) and [typed](internal/typed/) | Strict decoding, bounds, typed calls, named preconditions, postconditions, invariants and enumeration | Implemented within profiles |
| [protocol](internal/protocol/) and [scon](cmd/scon/) | Read-only local catalog, CLI, MCP stdio and typed preview tools | Implemented locally |
| [migrate](internal/migrate/) | Offline conversion of legacy BCS graphs | Implemented for Drafts 1–3 |
| [stackir](internal/stackir/) and [lean4](internal/lean4/) | Lowering to a stack machine, reference semantics, model proofs and translation checking | Experimental scalar subset |
| [gogen](internal/gogen/), [multilang](internal/multilang/), [emit](internal/emit/) and [worker](internal/worker/) | Deterministic source generation, subprocesses and finite comparison | Experimental local execution |
| [conformance](conformance/), [tests](tests/) and package tests | Independent examples, schema checks, negative controls and MCP integration | Implemented with partial independent coverage |
| [pricing-demo](cmd/pricing-demo/), [contract](internal/contract/) and [compare](internal/compare/) | Earlier YAML demonstration and comparison utilities | Retained for regression and historical context |

A CLI or MCP request selects immutable snapshots. The reader checks structure, types, imports and examples before evaluating a decision. Draft 3 adds checks at call boundaries. The interpreter can enumerate bounded root inputs. Independently, a backend can generate a Lean model or lower the scalar rule to stack IR for translation checks and code generation. [Evidence](docs/trust.md) must identify which path ran.

## Boundaries

The JSON schemas alone cannot decide semantic validity. The Python reader independently checks Draft 1 fixtures. Typed examples still depend on the Go evaluator for general semantics. MCP exposes only selected local contracts and tools. No hosted registry, language SDK stability guarantee, production execution service or automatic approval process is provided.

The [system model proposal](proposals/0001-system-model.md) explores capabilities, state transitions, permissions, time and physical measurements. The [historical migration design](docs/history/migration-architecture.md) describes a possible application. PHP extraction, Laravel execution, automated migration and deployed-binary equivalence are outside the current implementation.
