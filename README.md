# SCON · System Contract Object Notation

**Declare. Constrain. Verify.**

SCON is an experimental open-source language for describing what a system can do, which rules it must follow and how to check its guarantees.

[Try a contract](#try-a-system-contract) · [Choose a check](#choose-the-check) · [Long-term architecture](#long-term-architecture) · [Roadmap](#roadmap) · [Specification](SPECIFICATION.md)

![A SCON contract connects code and formal logic to AI, an autonomous car, robotics and spacecraft.](docs/assets/scon-overview.png)

You can use SCON to check how many tasks a scheduler admits or when an order qualifies for a discount. The [SCON Specification](SPECIFICATION.md) defines what each contract means independently of the Go tools.

The CLI currently reads the JSON-based [Drafts 1–3](spec/README.md). [SIP 0003](proposals/0003-native-source.md) proposes native `.scon` source with no JSON dependency. The native parser is still pending.

## Try a system contract

From the repository root with Go 1.25 or later, run

```sh
go build -trimpath -o bin/scon ./cmd/scon
./bin/scon typed check examples/systems/batch-limit.scon
./bin/scon typed verify examples/systems/batch-limit.scon
```

The [batch limit](examples/systems/batch-limit.scon) uses the Integer type in the existing typed-pricing/1 profile. For each queue depth from 0 to 4,096 the contract requires a full batch whenever possible, at most 256 tasks and no more tasks than are waiting. The verifier checks three guarantees over 4,097 inputs. It says nothing about scheduling fairness or concurrent arrivals.

## Find a disagreement

```sh
./bin/scon eval examples/discount.scon 10000
./bin/scon typed verify examples/guarantees/broken.scon
```

The first call returns 9,000 cents. The second command intentionally exits 1. The [faulty discount](examples/guarantees/broken.scon) starts one cent late. Its [counterexample](examples/guarantees/evidence/broken.json) records the input and failed property. A faithful translation can preserve that defect.

## Choose the check

| Question | Command or guide | Evidence |
| --- | --- | --- |
| Is this input admissible and what happens? | [CLI and MCP](docs/cli.md) | Single decision on a pinned snapshot |
| Are the declared guarantees met on the finite domain? | `scon typed verify` | Counts, exclusions and a counterexample on failure |
| Does Lean accept these obligations? | [scon prove](docs/backends/lean4.md) | Named theorems about a generated model |
| Does this stack IR preserve the decoded calculation and checks? | [scon verify-ir](docs/backends/translation.md) | Lean translation check for the supported scalar subset |
| What do the generated programs actually do? | [scon verify-all](docs/backends/multilang.md) | Local comparison of Go, Python and TypeScript |

The backends are experimental and limited to standalone numeric Draft 3 rules. Read the [assumptions and evidence limits](docs/trust.md) before relying on results. A proof attempt can remain open. No result authorizes deployment.

## Long-term architecture

The goal is to let different tools work from the same contract. A canonical intermediate representation (SCON IR) would give them a shared model of its rules and guarantees. The SCON Protocol would let systems discover contracts and exchange evidence about what each tool checked.

![The SCON Specification defines features, rules, invariants and guarantees. SCON IR connects AI agents, a compiler, a proof engine, a registry, migration tools and a runtime. The SCON Protocol connects those tools to software, robotics, automotive, aerospace, industry and AI systems.](docs/assets/scon-architecture.svg)

**Any Language. Any System. Any Era.**

The [current implementation](PROJECT_OVERVIEW.md#architecture-today) has an experimental [stack IR](docs/backends/translation.md) for a subset of numeric rules and a [local Draft 1 catalog](spec/protocol/README.md). The shared IR, broader evidence exchange and support for physical and autonomous systems are [research goals](ROADMAP.md).

## Roadmap

| Phase | Milestone | Status |
| --- | --- | --- |
| 1 | [Lean 4 proofs and conformance vectors](conformance/foundation/README.md) for the step model | ✅ Complete |
| 2 | [Native `.scon` syntax](proposals/0003-native-source.md) and [Core IR](docs/design/CORE_IR.md) | 🟡 Proposed |
| 3 | Native parser, type checker and evaluator | ⏳ Planned |
| 4 | Symbolic verification and Lean proofs for native contracts | ⏳ Planned |
| 5 | [Trace replay and conformance receipts](docs/design/EVIDENCE_AND_RECEIPTS.md) | ⏳ Planned |
| 6 | Cross-language contract discovery and evidence exchange | 🔭 Future |
| 7 | Temporal, distributed and physical systems | 🔬 Research |

Parser work awaits approval of the native syntax. See the [detailed roadmap](ROADMAP.md) for longer-term goals and verification criteria.

## Explore

- [Philosophy](PHILOSOPHY.md) · [Project overview](PROJECT_OVERVIEW.md) · [Language foundation proposal](proposals/0002-language-foundation.md)
- [Language drafts](spec/README.md) · [SCON Protocol](spec/protocol/README.md) · [Conformance](conformance/check.py)
- [Migration from BCS and BCP](docs/migration.md) · [Changes](CHANGELOG.md)
- [Build and contribute](CONTRIBUTING.md) · [Security](SECURITY.md) · [Third-party notices](THIRD_PARTY.md)

[Apache License 2.0](LICENSE) · [Migration validation](docs/publication-review.md)
