# SCON migration plan and source audit

## Starting point

The migration covered 149 non-build files. The inventory found 982 matches for Invariant, BCS, BCP and “business contract” across 125 files. Some refer to the mathematical term invariant. System-wide identifiers changed while rule IDs, domain terminology and the invariants predicate family stayed intact.

| Existing surface | Capability and status | Destination |
| --- | --- | --- |
| bcs, internal/bcsjson | Draft 1 bounded cent arithmetic, strict JSON parser and evaluator | internal/scalar and internal/sconjson |
| bcs/typed | Drafts 2 and 3, typed pricing, digest-pinned imports, named conditions and bounded comparison | internal/typed |
| bcp, cmd/bcp | Local catalog, CLI, digest-pinned MCP stdio tools | internal/protocol and cmd/scon |
| bcs/lean4, bcs/stackir | Experimental Lean generation, local checking, decoded scalar IR preservation and negative controls | internal/lean4 and internal/stackir |
| bcs/gogen, bcs/multilang, bcs/internal | Experimental Go, TypeScript and Python generation and local finite comparison | internal/gogen, internal/multilang, internal/emit and internal/worker |
| cmd/invariant, internal/contract, internal/compare | In-memory YAML discount demonstration with simulated implementations | cmd/pricing-demo plus existing internal packages |
| specifications, schemas, protocol, examples | Three draft profiles, protocol, historical proposal, pricing fixtures and evidence | spec, docs/history and examples |
| conformance, Go tests | Independent Python checks, Lean policy controls, CLI and MCP end-to-end tests | conformance, tests and colocated Go tests |

## Baseline

Go 1.27.5 linux/amd64, Lean 4.19.0, Python 3.10.12 and Node 24.11.1. Module verification, gofmt, go vet and the race-enabled Go suite passed. Requiring real Lean and script runtimes gave 71 passing test and subtest events across 10 packages and no skipped test cases. Python conformance passed 15 vectors, independent formulas for 1,000,001 discount and 50,001 shipping inputs, MCP exercises, cross-language replay and tamper rejection. The intentionally faulty rule had two unproved policy obligations, a faithful IR translation and a shared executable violation. Preserve all three distinctions.

## Migration sequence

1. Archive the original source and evidence separately. Preserve the GitHub license commit as the base for one SCON import.
2. Move the existing packages and tests. Update the module path, command, draft IDs, protocol, MCP names and IR. Keep profiles and numerical semantics stable. Verify old byte pins before recalculating them during offline conversion.
3. Regenerate the examples, imports, Lean sources and reports. Recheck positive and negative controls against the new bytes.
4. Separate the authoritative specification from implementation guidance and future proposals. Document trust boundaries, contribution and security practices.
5. Repeat the baseline checks from a clean checkout. Inspect licensing and generated output, then scan the working tree and history. See the [validation report](publication-review.md) for results and limitations.

A system declaration syntax, persistent registry, state machines, physical models, authorization semantics, temporal verification, PHP extraction and deployed-binary proofs remain future work.
