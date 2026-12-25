# Invariant v0.1 architecture

> **Historical proposal.** The runnable local prototype now separates [SCON Specification](../../spec/language/README.md) from [SCON Protocol](../../spec/protocol/README.md). This document describes the longer-term migration workflow.

Proposed design for the PHP-to-Go pricing pilot. The first deliverable is a local command that can explain and replay a migration failure.

## Two workflows

```mermaid
flowchart TD
  P[PHP source snapshot] --> F[PHP-Parser adapter]
  F --> S[Subset and range checks]
  C[Approved contract snapshot] -->|input bounds| S
  S --> I[Typed IR with source spans]
  I --> G[Go AST and go/format]
  G --> T[Reviewable Go source]
  P --> L[Isolated PHP worker]
  T --> R[Isolated Go build and worker]
  C --> O[Independent rule evaluator]
  C --> D[Input plan]
  D --> L
  D --> R
  D --> O
  L --> V[Compare by input]
  R --> V
  O --> V
  V --> E[Evidence bundle and regression fixtures]
```

Use a single Go CLI and local files. The PHP frontend runs as a helper process. Translation ends at a source file. Comparison starts from explicit snapshots of the PHP, Go and contract files. It never regenerates the candidate. A reviewer can supply an edited Go implementation or a deliberately broken test candidate.

## Package boundaries

| Path | Owns |
| --- | --- |
| cmd/invariant | Flags, composition, exit codes |
| frontend/php | Pinned PHP-Parser adapter, allowlist, source spans and versioned JSON output |
| internal/ir | Integer and boolean expressions, branches, returns, validation and range analysis |
| internal/gogen | Deterministic Go AST, formatting and source map |
| internal/contract | Strict schema, approval digest check, domain, independent evaluator and policy examples |
| internal/runner | Disposable builds, isolation, process limits and batch protocol |
| internal/compare | Input selection, three-way comparison, completeness and verdict |
| internal/evidence | Manifest, coverage, failures, replay fixtures and Markdown rendering |
| examples/discount | PHP, approved example policy, known-bad Go, corrected Go and expected fixtures |

Keep the contract evaluator independent of the PHP frontend, IR and Go generator. Keep the comparison logic free of process and filesystem calls. Test it with synthetic worker replies. The CLI wires the packages together.

## First contract

Start with one named policy implemented in the contract package. A reviewer checks its meaning and examples against merchant policy. Add policy types when a second real rule requires them. This illustrative YAML needs separate approval before use.

```yaml
version: 1
rule: discount
input: {name: subtotal_cents, min: 0, max: 1000000}
policy:
  kind: subtract_floor_fraction_at_or_above
  threshold_cents: 10000
  numerator: 1
  denominator: 10
examples:
  - {input: 9999, expected: 9999}
  - {input: 10000, expected: 9000}
  - {input: 10001, expected: 9001}
  - {input: 10009, expected: 9009}
  - {input: 10010, expected: 9009}
```

Below the threshold return the subtotal. Otherwise subtract floor(subtotal × numerator / denominator). Use exact integer arithmetic in the evaluator and validate the result fits int64. Multiplication here belongs to the policy evaluator only. The example PHP uses intdiv(subtotal, 10). Reject unknown fields, invalid bounds and inconsistent examples. Record human approval against the exact contract digest in a separate review record. Never update approval during repair.

## Translation checks

Accept one strict, standalone integer function. Represent comparisons as booleans and amounts as signed 64-bit integers. Require all paths to return an integer. Reject unknown syntax, dependencies and effects with a source location. Propagate conservative intervals through each operation using arbitrary precision for the analysis. Reject any possible intermediate overflow. Permit only the built-in intdiv with a positive constant divisor and a provably nonnegative dividend. Preserve original spans through lowering and emit a sidecar mapping generated statements to PHP spans.

## Comparison protocol

1. Snapshot all inputs and verify approval. Check the PHP subset against the contract bounds. Record source revision when available and hash actual file contents, including local edits.
2. Build the supplied candidate once with a fixed harness. Run PHP and Go in separate disposable environments using pinned 64-bit toolchains. Disable networking, exclude inherited credentials, restrict mounts and apply resource limits. Fail closed if isolation is unavailable.
3. Send the same ordered batches to both workers. For this demo use JSON lines with a batch ID and explicit inputs. Require one ordered input and integer result pair per request item. Decode integers exactly. Reject unexpected output, missing, duplicate or reordered replies, and failed exits.
4. Evaluate the approved rule independently for each input. Check PHP against Go, PHP against policy and Go against policy. Stream results and count only fully compared inputs. Save concrete failures immediately. Preserve them even if a later batch fails.
5. For exhaustive runs iterate the closed interval once, including both endpoints. Check coverage against the plan and require clean worker exits. For sampled runs record the exact selected inputs. Replay runs check saved inputs only.

## Verdict and evidence

| Condition | Result |
| --- | --- |
| PHP outside the subset or unsafe range | UNSUPPORTED |
| Missing approval, infrastructure failure, malformed reply or incomplete plan | INCONCLUSIVE |
| Complete run with any disagreement | MISMATCH |
| Complete clean sample or fixture replay | SAMPLED_PASS |
| Complete clean enumeration of the approved domain | EXHAUSTIVE_PASS |

An incomplete run with known mismatches reports INCONCLUSIVE and lists the mismatches prominently. Only EXHAUSTIVE_PASS qualifies for the pilot review gate. Human review remains required. No proof status is emitted.

Each run gets a new directory. Store a machine-readable report and derive Markdown from it. Include the command, mode, input plan, coverage, all three disagreement counts, worker errors, limits, tool versions, image digests, harness and binary hashes, contract approval and source snapshots. Include a replay command with relative paths and its pinned environment requirements. Keep the bundle local. Recompute evidence after any change. Store durable regression inputs separately from run directories and recompute expected results against the approved policy on replay.

## First executable milestones

1. **Decision logic.** Test three-way comparisons and incomplete coverage using in-memory replies. Include two implementations that both return 10000 when the approved result is 9000.
2. **Executable demo.** Run handwritten PHP and Go fixtures through the isolated runner on 9999, 10000 and 10001. Save and replay the failure at 10000. Correct the Go comparison and check all 1,000,001 inputs. Inject a truncated batch and verify the gate blocks.
3. **Translation.** Implement the frontend, IR checks and emitter. Reject a database call, unsafe addition and unsafe division. Check byte-identical regeneration and run the generated file through the same demo.
4. **Pilot.** Have a reviewer reproduce the discrepancy from a fresh bundle, then measure review time on a second authorized rule.

The initial demo uses trusted, hand-authored fixtures while the frontend is under development. Enable arbitrary user submissions only after the subset checks and isolation are in place. Defer AI suggestions, proof tooling and additional targets.
