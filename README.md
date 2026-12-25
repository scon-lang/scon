# SCON · System Contract Object Notation

**Declare. Constrain. Verify.**

SCON is an experimental open-source specification language for declaring what a system can do, the constraints on its behavior and the guarantees a reviewer can check. A `.scon` file is a versioned UTF-8 JSON document. Its meaning lives in the [SCON Specification](SPECIFICATION.md), independently of the Go tools.

Today the executable drafts describe deterministic decisions. Try a scheduler that admits up to 256 tasks, or a merchant that discounts an order at exactly 10,000 cents. Stateful, physical and autonomous systems are longer-term [design goals](ROADMAP.md).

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

## Explore

- [Philosophy](PHILOSOPHY.md) · [Project overview](PROJECT_OVERVIEW.md) · [Roadmap](ROADMAP.md)
- [Language drafts](spec/README.md) · [SCON Protocol](spec/protocol/README.md) · [Conformance](conformance/check.py)
- [Migration from BCS and BCP](docs/migration.md) · [Changes](CHANGELOG.md)
- [Build and contribute](CONTRIBUTING.md) · [Security](SECURITY.md) · [Third-party notices](THIRD_PARTY.md)

[Apache License 2.0](LICENSE) · [Migration validation](docs/publication-review.md)
