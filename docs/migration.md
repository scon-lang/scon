# Moving from Invariant, BCS and BCP

The [source audit](migration-plan.md) maps old packages to their new homes. The migration preserves the three dialects and their pricing semantics. Existing snapshots and approvals stay tied to their original bytes.

## Convert legacy contracts

Build with `go build -trimpath -o bin/scon ./cmd/scon`. Keep the original files. Supply the root first and all of its dependencies in any order.

```sh
./bin/scon migrate old/checkout.bcs.json old/discount.bcs.json old/shipping.bcs.json --out converted
./bin/scon typed check converted/checkout.scon converted/discount.scon converted/shipping.scon
```

The converter accepts legacy .bcs and .bcs.json files. It resolves imports by the SHA-256 of supplied bytes, rewrites the specification and child pins, checks the resulting graph, and writes compact JSON with a final newline into a new directory. It rejects duplicate names, mixed versions, changed or missing dependencies, extra files and invalid graphs. A standalone Draft 1 conversion takes a single file. Run `scon validate` on that result. Keep original descriptions, rule IDs and revisions for review.

A converted file can differ in whitespace and field order from the formatted examples here. Compare behavior and record the new digests. Review the policy binding and rerun verification before relying on a conversion. Regenerate source and bundles for the new contract. Historical reports remain evidence only for the corresponding historical inputs.

## Breaking changes

| Previous surface | Replacement |
| --- | --- |
| bcp executable, proposed bcs command | scon. The earlier YAML prototype has its own cmd/pricing-demo command. |
| bcs/draft-1 through bcs/draft-3 | scon/draft-1 through scon/draft-3. The profile IDs remain unchanged. |
| bcp/draft-1 | scon-protocol/draft-1 |
| list_business_contracts, get_business_contract | list_system_contracts, get_system_contract |
| invariant-bcp, invariant-bcs-typed | scon-protocol, scon-typed MCP server names |
| bcs-stack/1, BCS namespace | scon-stack/1, SCON Lean namespace |
| contract.bcs.json, bcs-prefixed generator IDs and fields such as all_match_bcs | contract.scon, scon-prefixed IDs and fields such as all_match_scon |
| BCP_REQUIRE_LEAN, BCP_REQUIRE_RUNTIMES | SCON_REQUIRE_LEAN, SCON_REQUIRE_RUNTIMES |
| invariant Go module, bcs and bcp library packages | github.com/scon-lang/scon with implementation packages under internal. External clients use contracts, CLI or MCP. |

Reconfigure clients and rediscover tools before use. The main readers require the new identifiers so an older artifact cannot silently acquire a new interpretation. The converter does not translate the separate archived Invariant proposal, YAML demo, code, evidence or approvals.
