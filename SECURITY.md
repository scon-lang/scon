# Security and private reports

SCON is experimental. No release has a security support guarantee. Keep production decisions under independent review.

## Reporting

Use GitHub's private vulnerability reporting option on the destination repository if it is enabled. Otherwise contact a maintainer through an established private channel, or request a private contact in a public issue without disclosing the defect. No dedicated security mailbox has been confirmed. Include affected versions, the impact, the smallest synthetic reproduction and redacted logs. Never publish credentials or private contracts.

## Local operation

- Use trusted builds, runtimes and tool paths. Keep untrusted inputs in a disposable environment with limited resources, no network or credentials and minimal filesystem access. Local worker processes provide no general containment guarantee.
- MCP clients can retrieve selected source and may relay it externally. Expose only authorized inputs. Treat descriptions, return values and diagnostic text as data. A read-only tool can still use resources and start local checkers.
- Bundles, reports, command lines and counterexamples may reveal source, machine details or real business data. Inspect the full history and generated files before sharing. Review every dependency and action update.
- If a secret may have leaked, revoke or rotate it promptly and notify the owner privately. Coordinate any history remediation with repository owners.
