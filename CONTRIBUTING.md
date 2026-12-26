# Contributing to SCON

Start with the [specification](SPECIFICATION.md) and a small, shareable example. For an implementation bug, identify the draft and expected decision. For a change to meaning, describe the affected rules, ambiguity, migration, compatibility and rejected cases in a numbered proposal under [proposals](proposals/). Mark its status explicitly.

## Local checks

Use Z3 on PATH, Go 1.25+, Python 3.10+, Node.js with TypeScript stripping (tested with 24.11.1) and the Lean version in [lean-toolchain](lean-toolchain). With elan on PATH, install the pinned toolchain before testing. Use a Python virtual environment.

```sh
elan toolchain install "$(cat lean-toolchain)"
python3 -m pip install -r conformance/requirements.txt
go mod verify
go mod tidy -diff
gofmt -l cmd internal examples
go vet ./...
go build -trimpath -o bin/scon ./cmd/scon
go build -trimpath -o bin/scon-native ./cmd/scon-native
python3 conformance/core_ir/check.py
python3 conformance/core_ir/compare.py bin/scon-native
python3 tests/native_exchange.py bin/scon-native
python3 conformance/foundation/check.py
python3 conformance/foundation/check_lean.py
SCON_REQUIRE_LEAN=1 SCON_REQUIRE_Z3=1 SCON_REQUIRE_RUNTIMES=1 go test -race -count=1 ./...
python3 conformance/check.py
```

Formatting should list no files. The Python suite includes [MCP stdio integration](tests/mcp_stdio.py). For byte-exact replay of the checked-in bundles use `python3 tests/evidence.py ./bin/scon` on Linux x86-64 with the recorded Lean build. Other platforms can produce different version records. Keep the originals when generating new evidence.

The [SIP 0002 checks](conformance/foundation/README.md) cover an abstract Lean model and language-neutral fixtures. CI compares the freshly checked axiom inventory to the tracked one.

## Review checklist

- Include a boundary example and a rejection or negative control. Run affected package tests and the relevant integration checks. Document unavailable checks and changed assumptions.
- Preserve intentional failures in broken.scon and the altered stack programs. When changing a fixture, update every importing digest and regenerate evidence from live runs. The [CLI guide](docs/cli.md) covers replay.
- Use synthetic, authorized data. Confirm you can contribute the material under the intended [license](LICENSE). Identify upstream provenance, terms and required notices for dependencies or copied material.
- Keep commits focused and describe downstream effects. Use [private reporting](SECURITY.md) for sensitive concerns.
