# Language and protocol drafts

The [SCON Specification](../SPECIFICATION.md) defines version selection and the authority of these documents. A conforming reader can be implemented independently of Go and MCP.

1. Read one UTF-8 JSON document per `.scon` file. Reject duplicate object keys after unescaping, unknown fields, invalid Unicode and unexpected JSON types. Numeric quantities use canonical decimal strings. The draft fixes the grammar, range, scale and operations.
2. Select [Draft 1](language/README.md), [Draft 2](language/draft-2.md) or [Draft 3](language/draft-3.md). Validate the entire document and supplied imports, including every branch and declared example. Reject missing or inconsistent snapshots.
3. Evaluate according to the selected draft with only the declared input and pinned graph. The same input and graph must give the same decision. Host rounding modes, local time zones, ambient state and implicit conversions cannot alter it.
4. Keep the outcome, exclusions, assumptions and scope intact. A missing result cannot be converted into an accepted value.

The [schemas](schemas/) check structure. Semantic checks include range analysis, compatible units of money, import resolution, examples and predicate evaluation. The [conformance suite](../conformance/check.py) illustrates these requirements with an independent Draft 1 implementation, reference formulas and selected typed cases.

[SCON Protocol](protocol/README.md) defines a local Draft 1 catalog. The typed MCP bindings are previews described in the language guides. Further protocol versions may support additional transports without changing the meaning of a contract.
