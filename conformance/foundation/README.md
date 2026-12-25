# SIP 0002 · Phase 1 checks

These files test the [proposed language foundation](../../proposals/0002-language-foundation.md) independently of the current JSON drafts. They provide a small Lean formalization and portable review vectors. The fixtures neither reserve native syntax nor define an interchange format.

## Replay

Use the repository's [pinned Lean toolchain](../../lean-toolchain) and Python 3.10+ as described in [Contributing](../../CONTRIBUTING.md). From the repository root run

```sh
python3 conformance/foundation/check.py
python3 conformance/foundation/check_lean.py
```

[check_lean.py](check_lean.py) calls Lean with warnings treated as errors and checks the precise set of per-theorem axiom reports. Its stdout is the reproducible [inventory](axioms.json). CI compares a fresh run against that file. After a deliberate proof change, redirect the successful output to a temporary file, review the differences and replace the inventory with that generated file. Never edit a verdict or remove a failing control.

## What the theorems cover

[Foundation.lean](Foundation.lean) works over elaborated mathematical values. `S` is a state carrier, `X` a request including any feature tag and `Y` a result carrier. Products give complete tuples, including Unit for an empty tuple. Typed terms evaluate on one immutable environment. Field projections and predicates are supplied as total Lean functions. A model supplies result and successor terms. A relation supplies no candidate selection function.

| Theorems in namespace `Foundation` | Scope |
| --- | --- |
| `candidate_unique`, `model_total`, `model_deterministic` | Each model and request has one raw pair and an unambiguous first failure or acceptance. An excluded request has no released result. The denotation may calculate a pure pair even for an excluded input. |
| `judge_iff`, `pass_append` | The inductive judgment agrees with the first failed check. Acceptance of a concatenation requires acceptance of both parts. |
| `observation_deterministic`, `observation_preserves`, `preserves` | A fixed observation has at most one judgment. Both accepted observations and successful model steps satisfy the step and successor invariants. Several different pairs may conform to one relation. |
| `induction_sound` | A valid initial set and a strengthening closed under **all raw admitted candidates**, including guarantee checks, imply reachable safety. |
| `Control.reachable_safe`, `Control.unreachable_bad` | Starting at zero, jumping to 3 at 2 is unreachable but refutes the unstrengthened induction premise. |
| `Control.reachable_bad` | Moving the faulty jump to the initial state exposes a reachable violation, even though no successful step reaches the invalid successor. |

The model takes well-typed bindings, declared domains, frame predicates and ordered named checks as premises. It abstracts over how a future frontend produces them. It does not verify source decoding, expression elaboration, the Python oracle, live telemetry, receipt signatures, solver output or a deployed implementation. The two safety controls are proved propositions about faults. They are distinct from a failed proof attempt.

## Reading the fixtures

[vectors.json](vectors.json) contains independent expected examples. [check.py](check.py) evaluates their small domains with hand-written formulas and a queue. No contract parser or external process is involved. JSON numbers here are small exact integers. `null` means missing evidence or no break index according to position. `{}` is an observed empty state. The model definitions are the [six matched examples, Scheduler and Entry](../../docs/design/SYNTAX_ALTERNATIVES.md) and [stateless Router](../../docs/design/VERIFICATION_MODEL.md).

- **exploration** maps each model to `[reachable states, requests, admitted, excluded]`. Start Counter at zero, Transfer at (10,0), Door closed and the other systems empty. Explore all feature inputs including exclusions. False results count as admitted.
- **models** contains `[feature, pre, inputs, [status, valueOrFailure, successor]]`. Use Unit for successful operations without data. Failures return the unchanged abstract state. Mutations remove the counter guard, credit one too little, increase only the decision cap to 11, allow either credential, ignore the clear signal or reset the sample clock to zero. The missing Door frame is a static case.
- **observations** contains `[feature, pre, inputs, observed, judgment]`. The observation must contain both a result and post-state, even for empty state. The suffix after a colon identifies the first failed check.
- **traces** uses an exact Transfer binding. Each row is `[index, [a,b], amount, response, [postA,postB]]`. Each expected receipt is `[verdict, conforming count, excluded indices, first break index]`. Indices start at zero. A missing row breaks at the expected index. A matching exclusion with observed stasis preserves continuity. These are [receipt judgment](../../docs/design/EVIDENCE_AND_RECEIPTS.md) fixtures only. No keys, signatures or canonical wire format are assumed.
- **floor** contains `[dividend, literal divisor, expected]`. Use mathematical floor for negative dividends and reject nonpositive divisors.
- **static** contains `[kind, data, expected]`. Enum data specifies declared type, member set, observed type and member. Record data gives declared and supplied names. Frame data gives declared fields, next or change fields and unchanged fields. Compare exact coverage including duplicates.

A passing fixture run establishes agreement of these example formulas with these expectations. An independent implementation must still be checked on the same vectors. Preserve all negative controls and review changes to expectations independently.
