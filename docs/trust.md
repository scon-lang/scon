# Reading SCON evidence

Start with the question the check answers. Keep the exact source graph, digest, policy revision, input binding, assumptions, toolchain and report together. Check that the recorded artifacts match the ones under review.

| Classification | Report indicators | Reviewer action |
| --- | --- | --- |
| Proven | PROVED for a named theorem, ALL_CHECKED for the emitted set in one scope | Inspect the model, premises, theorem statements and accepted axioms. Recheck locally. |
| Violated | GUARANTEE_VIOLATION or MISMATCH | Replay the counterexample on the exact inputs. A shared defect can survive translation. |
| Translation differs | IR_MISMATCH | Inspect the decoded discrepancy. Structural inequality alone need not imply a different observable decision. Check any certified counterexample separately. |
| Bounded verification | EXHAUSTIVE_PASS | Check the declared finite domain, actual completions, exclusions and per-property coverage. Scope may be the interpreter or recorded local builds. |
| Observed | OK or SAMPLED_PASS | Retain the actual inputs. Only those observations are covered. |
| Unsupported | UNSUPPORTED | Use a supported subset or another reviewed method. |
| Unknown | UNPROVED, INCONCLUSIVE, missing results or interrupted runs | Keep open. A failed tactic alone cannot refute a property. |
| Invalid or excluded | INVALID_IR, INVALID_CONTRACT, ARTIFACT_ERROR, OUT_OF_DOMAIN or PRECONDITION_FAILED | Resolve invalid inputs or bindings. Root exclusions count separately. A failed child requirement violates the caller's obligation. |

TYPECHECKED covers static checks and examples. Generation emits definitions and obligations without awarding proof credit. An accepted theorem in a partially checked bundle covers only its stated claim. A change to an artifact or toolchain calls for a fresh run.

## Trusted computing base and assumptions

- **Intent and binding.** Reviewers supply independent policy examples, authority, units, ranges, dependencies and application bindings. Byte digests support identity checks. They cannot authenticate an owner or establish that the chosen rule is complete.
- **Interpreter.** Trust the parser, type and range analysis, graph loader, evaluator, enumeration order, resource accounting and report writer. Excluded inputs, skipped branches and unreachable children can leave obligations unexercised.
- **Lean.** Trust the mapping from bytes to the generated model, Lean's kernel and installed toolchain, the process wrapper and report interpretation. The checker requires a clean final check and accepts only propext, Quot.sound and Classical.choice as foundational axiom dependencies. Inspect each theorem's actual list. A generated theorem can faithfully describe the wrong policy.
- **IR.** The translation proof links the decoded scalar model and decoded program under the recorded semantics. Parsing, reification and the correspondence of that model with the intended system remain trusted. Generated Go, Python, TypeScript, native compilation and deployment are separate steps.
- **Execution.** Trust the generators, comparison drivers, interpreter, host tools, OS, hardware and recorded builds. Exhaustive agreement on finite inputs cannot settle behavior outside those inputs or in a surrounding service. Local subprocesses share the host security boundary.

The [faulty rule](../examples/guarantees/broken.scon) has a [checked translation](../examples/guarantees/translations/broken/report.json), [open policy obligations](../examples/guarantees/proofs/broken/report.json) and a [concrete executable violation](../examples/guarantees/evidence/multilang/broken.json). Each is meaningful at its own scope.
