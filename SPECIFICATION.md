# SCON Specification

System Contract Object Notation describes admissible inputs, decisions and the obligations of a system. The [language drafts in spec/](spec/README.md) are authoritative for the versions they define. Each version is experimental. An implementation can support a subset if it identifies that subset and fails explicitly outside it.

| Required specification | Profile | Contents |
| --- | --- | --- |
| [scon/draft-1](spec/language/README.md) | integer-pricing/1 | A bounded integer function over cents |
| [scon/draft-2](spec/language/draft-2.md) | typed-pricing/1 | Exact numeric types, records, time values and pinned calls |
| [scon/draft-3](spec/language/draft-3.md) | typed-pricing/1 | Draft 2 value and expression semantics plus named guarantees |
| [scon-protocol/draft-1](spec/protocol/README.md) | Local catalog | Exchange of Draft 1 snapshots, decisions and observations |

A reader selects a dialect by the exact specification and profile pair. File names, program versions and transports have no influence on that choice. Draft 3 inherits Draft 2 except where it explicitly changes the document or evaluation rules. Mixing drafts in one graph is invalid. A future change to meaning requires a new identifier and a migration description.

## How to interpret the drafts

The wire format, type rules, expression semantics, identity, evaluation and result definitions in the selected draft take precedence over example files, schemas, command output and tests. Local resource ceilings, tool bindings, command examples, deployment advice and backend guides describe implementations. Report discrepancies against a named draft with a minimal example. Avoid relying on unspecified behavior.

A contract has a stable rule identifier and a revision. A digest identifies a particular byte sequence. Archive the exact contract graph, language draft, environment, external policy decision and evidence together. A changed digest requires fresh review of the binding and fresh evidence.

See [verification scope](docs/trust.md) for the meaning of individual checks. Proposals, archived designs and the YAML demonstration do not extend the language.
