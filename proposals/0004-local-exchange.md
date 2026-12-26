# SIP 0004 · Local discovery and evidence exchange

**Experimental Phase 6 implementation for review.** This profile applies to [native SCON 0.1](0003-native-source.md). It leaves language semantics, the [Draft 1 catalog](../spec/protocol/README.md), native Core identities and existing replay receipts unchanged. It defines no network service, external lookup or signature scheme.

## Reproduce an exchange

Use Go 1.25+ and Python 3.10+ from the repository root. Save the [README counter](../README.md#native-scon-01) as `counter.scon` and the [three observed steps](../docs/design/EVIDENCE_AND_RECEIPTS.md#native-replay-profile) as `counter.trace`. Use a fresh directory for outputs.

```sh
go build -trimpath -o bin/scon-native ./cmd/scon-native
bin/scon-native discover counter.scon > contracts.catalog
bin/scon-native evidence counter.scon counter.trace > counter.evidence
python3 conformance/core_ir/exchange.py inspect contracts.catalog counter.scon counter.evidence counter.trace
bin/scon-native check-evidence counter.scon counter.trace counter.evidence
```

Python should report a structurally consistent claim with two conforming steps and one exclusion. The last command performs a fresh Go replay and requires byte-for-byte agreement. Try discovery in the reverse direction too.

```sh
python3 conformance/core_ir/exchange.py discover counter.scon > other.catalog
bin/scon-native check-catalog other.catalog counter.scon
```

For an open obligation, keep the generated source as a separate artifact. The last three commands below intentionally return 1. Neither reader runs Lean on the exchanged file.

```sh
bin/scon-native emit-lean counter.scon > counter.lean
bin/scon-native evidence counter.scon --lean > open.evidence
python3 conformance/core_ir/exchange.py inspect contracts.catalog counter.scon open.evidence counter.lean
bin/scon-native check-evidence counter.scon --lean open.evidence
```

Use `prove-lean` on a locally reviewed source for a separate [kernel check](../docs/design/VERIFICATION_MODEL.md#native-checker-results). This version cannot transport a checked theorem.

## Discovery rules

The caller supplies every file. Neither a catalog nor a packet selects a path. Parse, bind and type-check each source once per discovery call. Discovery identifies a valid source with well-formed Core IR. Initialization, reachability, execution and proof checks are separate.

All exchange files use ASCII, one space between fields, LF after every line including the last, no blank lines and no additional fields. Names follow the native identifier rules. Digests are 64 lowercase hexadecimal characters. Source and supporting artifact hashes are SHA-256 over exact file bytes. Core hashes use the [Core profile](../docs/design/CORE_IR.md). The local tools limit a source, catalog, packet or supplied supporting artifact to 4 MiB each.

```text
scon-catalog 0.1
contract 0.1 NAME SOURCE_SHA256 CONTRACT_IR_HASH
```

Include one or more contract rows sorted by ascending ASCII system name. Collapse identical selections when producing. Reject different snapshots of the same name even if their Core hashes agree. A reader rejects duplicate or unordered rows. There is no implicit latest revision. Use separate catalogs for conflicting revisions. Select a contract by its complete row. Retain the expected catalog or pins independently.

Go checks the complete catalog against the provided source set. The Python inspector validates the catalog framing and order, then independently derives the selected row from the supplied source. Other rows remain unverified until their sources are provided.

## Evidence records

Each packet contains exactly one contract row from discovery and one of the following payloads. The final ID is SHA-256 over ASCII `scon/exchange/0.1`, a zero byte and the exact bytes of all preceding lines including the last LF. The ID line itself is excluded. Unknown versions and methods are errors.

```text
scon-evidence 0.1
contract 0.1 NAME SOURCE_SHA256 CONTRACT_IR_HASH
replay TRACE_FILE_SHA256 RECEIPT_ID
RECEIPT_BODY
exchange_id EXCHANGE_ID
```

Use the unmodified [Phase 5 receipt body](../docs/design/EVIDENCE_AND_RECEIPTS.md#native-replay-profile) on one line. This includes the observation binding, canonical trace ID, method, scope, premise owners and bases, support, tool, limits and trust assumptions. The receipt ID uses domain `scon/evidence/0.1`, a zero byte and the exact body without the LF. The additional trace file digest binds original bytes even when whitespace changes leave the normalized trace unchanged. Retain the trace separately as the witness.

| Replay verdict | Support | Interpretation |
| --- | --- | --- |
| Conforms | Observation | Continuous complete segment with at least one admitted success |
| Excluded | Exclusion | Every request cleanly excluded, no conformance credit |
| Violates | Counterexample | Reported binding or provider discrepancy at the break |
| Incomplete | Diagnostic | Missing observations or empty segment |
| Invalid | Diagnostic | Request outside the replay claim |

The scope is the continuous prefix [0, end). The break, when present, is at end. An excluded request at that boundary can appear in the exclusion list without contributing to prefix coverage. Each covered step has a complete observation. Clean exclusions require both a matching response and unchanged state. An optional binding pin identifies the Core. It does not establish authority over observations.

```text
scon-evidence 0.1
contract 0.1 NAME SOURCE_SHA256 CONTRACT_IR_HASH
lean scon-native-lean4/0.2 leanprover/lean4:v4.19.0 LEAN_FILE_SHA256 Open
obligation THEOREM_NAME
exchange_id EXCHANGE_ID
```

Include every named obligation in generation order starting with `init_fits`. Require unique names. The separate generated artifact contains the statements, including premises and scope. Its presence leaves all obligations open. A relation feature cannot generate a reference-model proof plan.

## Inspection and failure behavior

- The [Python reader](../conformance/core_ir/exchange.py) uses its own native frontend and [observation decoder](../conformance/core_ir/observations.py). It checks digests, support, prefix accounting, exclusions and ordered premise labels or the Lean inventory. It never evaluates contract predicates or validates the truth of reported judgments. It can inspect a packet on a machine without Go, Lean, Z3 or the original producer.
- The [Go checker](../internal/core/exchange.go) regenerates the entire packet from locally supplied source and trace, or from source and the explicit `--lean` selector. It compares bytes before reporting a match. Replaying with the same evaluator can reproduce a shared implementation error.
- Exit 0 means successful catalog processing or a matching Conforms report at the selected check's scope. Exit 1 preserves a nonconforming, excluded, invalid, incomplete or open report. Export writes the packet even on exit 1. Python also returns 1 with `inspection=Incomplete` if the supporting file is absent. Exit 2 means an invocation, input, version, integrity or processing error. No exit code authorizes deployment.
- These records are unsigned. Anyone able to replace both data and digests can issue another internally consistent claim. Keep trusted selections separate. Do not execute exchanged source, expose sensitive traces or treat a matching ID as provenance. Signed evidence, remote discovery, verified producer identity, portable proof certificates and a second semantic evaluator remain open.

Run [the interoperability suite](../tests/native_exchange.py) with `python3 tests/native_exchange.py bin/scon-native`. The suite generates its artifacts from current tools and temporary fixture files.
