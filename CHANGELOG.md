# Changelog

## Unreleased · SCON migration

- Adopted System Contract Object Notation, `.scon` JSON files, the `scon` command and the github.com/scon-lang/scon module. Moved implementation packages under internal.
- Updated draft, protocol, MCP, stack IR, generator and report identifiers. See [breaking changes and conversion](docs/migration.md) before changing clients or replaying evidence.
- Preserved three pricing drafts, the original YAML demonstration and the Lean, Go, Python and TypeScript workflows. Regenerated example bundles including negative controls.
- Added an offline converter for legacy BCS graphs and a queue batch-size contract using the current integer semantics.
- Separated language drafts, backend documentation, conformance, integration tests and proposals. Added read-only CI and contribution guidance.

There is no stable language release or production assurance claim.
