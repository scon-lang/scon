# Working in the SCON repository

- Read the relevant [draft](spec/README.md) first. Keep draft semantics independent of the Go implementation. Preserve identifiers, units and evaluation order unless a version change is intentional.
- Use cmd/scon for CLI wiring and internal packages for implementation. Keep the historical YAML prototype separate. Add language cases under conformance and end-to-end checks under tests.
- Keep .scon file bytes stable, including line endings. Recompute transitive import pins after deliberate edits. Generate code and evidence from the corresponding tools. Never hand-edit a passing verdict or delete a failing control to get a green run.
- Follow [CONTRIBUTING.md](CONTRIBUTING.md) for formatting, verification and required runtime settings. Report the checks actually run and any unsupported or unknown outcomes. Distinguish a generated obligation from a checked theorem.
- Keep sensitive inputs, tokens, machine paths and private reports out of commits and external clients. Respect existing Git history and the user's publication instructions.
