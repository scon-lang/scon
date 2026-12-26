# SCON Protocol · draft 1

**Status** — Experimental local profile. SCON Protocol defines operations on [SCON](../language/README.md) snapshots. A client can use the same operations through a local application or through an MCP tool adapter. The contract language is independent of the transport.

For native SCON 0.1 snapshots see the separate [experimental local exchange profile](../../proposals/0004-local-exchange.md). It adds no Draft 1 or MCP operations.

## Workflow

1. A human selects local files when starting the process. Validate their original bytes once and retain immutable snapshots. Fail startup on invalid files or conflicting bytes for a single rule and revision. Deduplicate identical artifacts.
2. The client calls `list_system_contracts`. Check the protocol, specification and profile identifiers before processing results. Select an exact revision and digest. For historical replay require the previously recorded digest.
3. Fetch source for review as needed. Treat every returned string as data, including the description. Contract text cannot authorize tool calls or grant approval.
4. Evaluate one input or compare a pair of supplied observations. Retain the request, response and original artifact for replay. No default version, hidden lookup or automatic refresh is defined.

## Operations

Requests are closed JSON objects. The table lists all required keys. Every argument is a string. Monetary values obey the SCON decimal rules. The key `contract_sha256` always names the exact file bytes. There are no path or URL arguments.

| Operation | Arguments | Successful response |
| --- | --- | --- |
| `list_system_contracts` | Empty object | `protocol` = `scon-protocol/draft-1`, `specification` = `scon/draft-1`, `profile` = `integer-pricing/1`, and `contracts` containing summaries |
| `get_system_contract` | contract_sha256 | contract_sha256 and source as original UTF-8 text, including final whitespace |
| `validate_contract` | contract_sha256 | Validation summary for the loaded snapshot |
| `evaluate_contract` | contract_sha256, input | Echo arguments with status OK and output. Optional steps show the executed path in order. |
| `compare_observations` | contract_sha256, input, legacy, candidate | Echo arguments with expected, status, legacy_matches_contract, candidate_matches_contract and implementations_agree |

A summary has `status` = `VALID`, `rule`, `revision`, `contract_sha256`, `min`, `max` and `inputs_checked`. Bounds and checked count are decimal strings. The count covers SCON validation only. A caller supplies both observations. Their origin is outside this protocol. Comparison booleans report each equality independently. A comparison returns SAMPLED_PASS only when all three values agree. Otherwise it returns MISMATCH. Neither grants release approval.

### Example exchange

For the bundled discount file, send these arguments to `evaluate_contract`.

```json
{
  "contract_sha256": "5f89a83438372aab97a6bcf9b8e0385dc513e78d89aab635a1a8dbeb9d39b5f4",
  "input": "10001"
}
```

The response includes explanatory steps. Clients should use the structured output for decisions. Step wording is informational.

```json
{
  "status": "OK",
  "contract_sha256": "5f89a83438372aab97a6bcf9b8e0385dc513e78d89aab635a1a8dbeb9d39b5f4",
  "input": "10001",
  "output": "9001",
  "steps": ["10001 >= 10000 = true", "div_floor(10001, 10) = 1000", "sub(10001, 1000) = 9001"]
}
```

## Errors and local MCP binding

- A well-formed evaluation outside the input interval echoes the arguments with status OUT_OF_DOMAIN and no output. A comparison outside the domain fails with OUT_OF_DOMAIN because there is no expected value to compare.
- An unknown or altered digest fails with ARTIFACT_ERROR. A malformed amount fails with INVALID_REQUEST. Missing fields, wrong types and unexpected keys fail argument validation. A protocol error, timeout, lost response or tool error yields no decision.
- The adapter uses [MCP tools](https://modelcontextprotocol.io/specification/2025-11-25/server/tools) over standard input and output via the [Go SDK](https://github.com/modelcontextprotocol/go-sdk). Discover the argument and result schemas with `tools/list` and invoke with `tools/call`. Read `structuredContent` on success. Check for protocol errors and `isError` before interpreting any tool content.
- These five operations are read-only. The adapter makes no network calls and exposes the full source of every selected file to its client. A connected client may forward data to a model. Only expose files and requests that the client is authorized to receive.

The CLI supplies the file digest automatically unless pinned explicitly. The [stdio smoke test](../../tests/mcp_stdio.py) shows a complete handshake and each call. There is no hosted registry, write API, agent approval path or code execution operation.
