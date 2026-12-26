# SCON roadmap

SCON is experimental. The [README](README.md#roadmap) summarizes these phases. Implemented means that the scoped feature and its checks exist. The evidence applies to the named model, fixtures and tools. No phase carries a release date.

| Phase | Milestone | Status | How to check the current scope |
| --- | --- | --- | --- |
| 1 | Step semantics | ✅ Complete | Check the [Lean foundation and independent vectors](conformance/foundation/README.md), including failing controls and the axiom inventory. |
| 2 | Native source and canonical Core IR | 🟢 Implemented | Compare the [Python and Go readers](conformance/core_ir/README.md) on canonical bytes, digests and rejected native inputs. |
| 3 | Native frontend and execution | 🟢 Implemented | Run the [native CLI](cmd/scon-native/main.go) and [model tests](internal/core/core_test.go). Check type errors, exact evaluation, exclusions, reachable traces and incomplete searches. |
| 4 | Symbolic verification and Lean 4 | 🟢 Implemented | Run [live Z3 and pinned Lean tests](internal/core/symbolic_test.go) and [checker failure controls](internal/core/checker_test.go). Require independent replay of solver witnesses and a complete Lean axiom inventory. |
| 5 | Local replay and unsigned receipts | 🟢 Implemented | Run [replay tests](internal/core/trace_test.go) for model and relation features, exclusions, gaps, mismatches and altered receipt bodies. |
| 6 | [Local Go and Python discovery and evidence exchange](proposals/0004-local-exchange.md) | 🟢 Implemented | Run the [interoperability suite](tests/native_exchange.py) in both discovery directions. Distinguish reported violations, open Lean obligations and missing observations without invoking the producer. |
| 7 | Temporal, distributed and physical systems | 🔬 Research | Specify concurrency, clocks, sampling, units and uncertainty. Check deadlines, conversions, mixed versions and unknowns against independent models. |

## Reproducing a milestone

Follow the [local check instructions](CONTRIBUTING.md#local-checks). Require Lean, Z3 and the language runtimes for a full run. A skipped checker leaves its outcome unknown. The [CI workflow](.github/workflows/ci.yml) also compares the foundation inventory and replays the Linux evidence bundles.

Phase 4 covers reference models. Solver admission witnesses may be unreachable. The Lean checker separately searches for reachable admissions. Neither result certifies a deployed implementation. Phase 5 checks supplied observations for both reference models and relations. A [receipt](docs/design/EVIDENCE_AND_RECEIPTS.md#native-replay-profile) binds evidence to a local claim and depends on the caller for faithful capture.

## Longer-term acceptance criteria

The [existing drafts](spec/README.md) retain pure functions, typed imports, named guarantees, MCP, scalar Lean and cross-language experiments. Preserve positive and negative fixtures on recorded toolchains. The local Draft 1 catalog remains separate from native discovery.

- **Portable semantics.** Cover every operator and error with accepted and rejected vectors. Require an independent typed evaluator to agree on outputs, exclusions, failures and applicable import pins. Canonical byte agreement alone cannot close this work.
- **Wider evidence interchange.** Phase 6 covers local unsigned replay and open Lean obligations. Independent semantic replay, checked proof exchange, authenticated provenance and remote discovery remain open.
- **System modeling.** Evaluate [SIP 0001](proposals/0001-system-model.md) for events, permissions and composition. Compare accepted transitions and rejected traces across two independent models.
- **Wider assurance.** Identify each checked generated artifact, its relationship to deployed code and every trusted step left in the translation and observation chain.

Software, finance and distributed systems are candidates for composition and replay. AI agents raise questions about delegated authority. Robotics, automotive, industrial and aerospace applications require explicit environment models and independent domain review. No safety certification is implied.
