# SCON migration validation

The initial SCON import follows the repository's existing [Apache License 2.0](../LICENSE) commit. The development history and original snapshots were archived separately. The comparisons below cover the code, contracts and generated artifacts in this import.

## What changed

See the [inventory and package map](migration-plan.md), [compatibility guide](migration.md) and [architecture](../PROJECT_OVERVIEW.md). The supplied CLI was bcp. The migration retained its workflows under cmd/scon, kept cmd/pricing-demo and converted nine original contract documents. An offline converter supports both historical extensions. MCP client configuration, module imports, wire identifiers and report readers need updating.

## Validation

The baseline and migrated code ran on Linux amd64 with Go 1.27.5, Lean 4.19.0, Python 3.10.12 and Node.js 24.11.1. The migrated code was tested in a clean local checkout. See the [local checks](../CONTRIBUTING.md#local-checks) to reproduce the suite.

| Check | Original | SCON |
| --- | --- | --- |
| Module verification, Go formatting and vet | Passed | Passed, also clean module tidy diff |
| Race-enabled Go tests with required Lean and runtimes | 71 passing tests and subtests across 10 tested packages | 75 passing across 12 tested packages, zero failed or skipped tests |
| Independent Draft 1 conformance | 15 vectors and both complete example domains | Same, plus a byte-for-byte comparison of both CLIs' 1,050,002 table rows |
| Typed contracts and MCP stdio | Passed | Passed, including renamed server identities, replay, digest checks and tamper rejection |
| Cross-language comparison | Go, Python and TypeScript agreed and exposed the shared defect | Same, plus a 4,097-input batch example and strict TypeScript checks on the three checked-in modules |
| Lean policy checks | Two open obligations on the faulty rule | Discount 7/7, shipping 4/4, faulty discount 5/7. A separate scheduler run checked 5/5. |
| Scalar translation | Faithful faulty translation and two altered IR controls | All three base translations checked. Both altered programs yielded IR_MISMATCH. All eight saved policy and translation bundles replayed exactly. |

The two original typed order examples matched after conversion and in the formatted SCON fixtures. The YAML demo retained its four expected outcomes. The workflow passed local actionlint checks. The typed checkout still reports INCONCLUSIVE for full enumeration because of its DateTime field. Read [evidence limits](trust.md) before interpreting the results.

## Source and dependency review

The original directory contained 149 non-build files and no local Git history or license. SHA-256 checks confirmed that the archived snapshot preserved the supplied files. The import retains the repository's original license file. [Third-party notices](../THIRD_PARTY.md) cover the dependency inventory, mixed licensing terms and upstream attribution.

Gitleaks 8.24.3 reported no findings in the original directory, migrated working tree or reviewed Git history. A separate inspection covered generated sources, reports, path markers and contact information. Machine-local binaries and replay scratch files were excluded from the import. These checks have limited coverage and cannot establish ownership or rule out every disclosure.
