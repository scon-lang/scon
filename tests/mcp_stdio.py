"""Black-box MCP test. Use the actual stdio server, with no Python MCP SDK."""

from hashlib import sha256
from pathlib import Path
import json
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def check(test, message):
    if not test:
        raise ValueError(message)


def connect(server, expected_name):
    def request(method, params, seq):
        msg = {"jsonrpc": "2.0", "method": method, "params": params}
        if seq:
            msg["id"] = seq
        print(json.dumps(msg), file=server.stdin, flush=True)
        if seq:
            reply = json.loads(server.stdout.readline())
            check(reply.get("id") == seq, reply)
            return reply

    def call(name, args, seq, expect_error=False):
        msg = request("tools/call", {"name": name, "arguments": args}, seq)
        result = msg.get("result", {})
        if expect_error:
            check("error" in msg or result.get("isError"), msg)
            return
        check(not result.get("isError") and "structuredContent" in result, msg)
        return result["structuredContent"]

    hello = request("initialize", {
        "protocolVersion": "2025-11-25", "capabilities": {},
        "clientInfo": {"name": "scon-conformance", "version": "1"},
    }, 1)
    check("tools" in hello["result"]["capabilities"], hello)
    check(hello["result"]["serverInfo"]["name"] == expected_name, hello)
    request("notifications/initialized", {}, None)
    tools = request("tools/list", {}, 2)["result"]["tools"]
    check(all(t["annotations"]["readOnlyHint"] for t in tools), tools)
    return call, {t["name"] for t in tools}


def exercise(server, path):
    call, names = connect(server, "scon-protocol")
    check(names == {
        "get_system_contract", "list_system_contracts", "validate_contract",
        "evaluate_contract", "compare_observations",
    }, names)
    listing = call("list_system_contracts", {}, 3)
    check(listing["protocol"] == "scon-protocol/draft-1" and len(listing["contracts"]) == 2, listing)
    data = path.read_bytes()
    ref = {"contract_sha256": sha256(data).hexdigest()}
    path.write_bytes(data + b" ")
    check(call("get_system_contract", ref, 4)["source"].encode() == data, "snapshot changed")
    check(call("validate_contract", ref, 5)["inputs_checked"] == "1000001", "bad count")
    args = {**ref, "input": "10001"}
    decision = call("evaluate_contract", args, 6)
    check(decision["output"] == "9001" and len(decision["steps"]) == 3, decision)
    obs = call("compare_observations", {**args, "legacy": "10001", "candidate": "10001"}, 7)
    check(obs["status"] == "MISMATCH" and obs["implementations_agree"], obs)
    out = call("evaluate_contract", {**ref, "input": "1000001"}, 8)
    check(out["status"] == "OUT_OF_DOMAIN" and "output" not in out, out)
    call("get_system_contract", {"contract_sha256": sha256(path.read_bytes()).hexdigest()}, 9, True)
    call("get_system_contract", {**ref, "path": "unselected.json"}, 10, True)
    call("evaluate_contract", {**ref, "input": 10000}, 11, True)
    call("evaluate_contract", {**ref, "input": "010000"}, 12, True)
    return ref["contract_sha256"]


def exercise_typed(binary):
    folder = ROOT / "examples/typed"
    root, pricing, shipping = (folder / f"{name}.scon" for name in ("checkout", "discount", "shipping"))
    order = folder / "order.json"
    digest = sha256(root.read_bytes()).hexdigest()
    command = [binary, "typed", "eval", "--sha256", digest, root, order, pricing, shipping]
    cli = json.loads(subprocess.check_output(command, timeout=5))
    check(cli["output"] == {"currency": "HKD", "amount": "90.01"}, cli)
    with subprocess.Popen([binary, "typed", "mcp", root, pricing, shipping],
                          text=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as server:
        try:
            call, tools = connect(server, "scon-typed")
            check(tools == {"describe_typed_contract", "evaluate_typed_contract"}, tools)
            desc = call("describe_typed_contract", {}, 3)
            check(desc["source"].encode() == root.read_bytes(), "wrong root source")
            check(desc["summary"]["contract_sha256"] == digest, desc["summary"])
            args = {"contract_sha256": digest, "input_json": order.read_text(encoding="utf-8")}
            check(call("evaluate_typed_contract", args, 4) == cli, "CLI and MCP disagree")
            call("evaluate_typed_contract", {**args, "contract_sha256": "0"*64}, 5, True)
            call("evaluate_typed_contract", {**args, "input_json": "{}"}, 6, True)
            call("evaluate_typed_contract", {**args, "path": "another.json"}, 7, True)
            out = call("evaluate_typed_contract", {**args, "input_json": args["input_json"].replace("100.01", "10000.01")}, 8)
            check(out["status"] == "OUT_OF_DOMAIN" and "output" not in out, out)
            server.stdin.close()
            check(server.wait(timeout=5) == 0, "server failed")
        finally:
            if server.poll() is None:
                server.kill()
    print("Draft 2: CLI and both typed MCP tools passed")


def exercise_guarantees(binary):
    folder = ROOT / "examples/guarantees"
    root = folder / "broken.scon"
    ref = {"contract_sha256": sha256(root.read_bytes()).hexdigest()}
    cli = subprocess.run([binary, "typed", "verify", root], capture_output=True, timeout=5)
    report = json.loads(cli.stdout)
    check(cli.returncode == 1 and report["status"] == "MISMATCH", report)
    with subprocess.Popen([binary, "typed", "mcp", root], text=True,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as server:
        try:
            call, tools = connect(server, "scon-typed")
            check({"generate_lean_definition", "prove_typed_contract", "verify_typed_contract",
                   "generate_stack_ir", "verify_stack_ir", "generate_go_implementation", "verify_generated_go",
                   "generate_python_implementation", "generate_typescript_implementation",
                   "verify_generated_implementations"} <= tools, tools)
            summary = call("describe_typed_contract", {}, 3)["summary"]
            check(summary["properties_declared"] == 6 and summary["status"] == "TYPECHECKED", summary)
            check(call("verify_typed_contract", ref, 4) == report, "different CLI/MCP verification")
            call("verify_typed_contract", {"contract_sha256": "0"*64}, 5, True)
            example = report["counterexample"]
            check(example["root_input"] == json.loads((folder / "boundary.json").read_bytes()), example)
            args = {**ref, "input_json": json.dumps(example["root_input"])}
            decision = call("evaluate_typed_contract", args, 6)
            check(decision["failure"] == example["failure"] and "output" not in decision, decision)
            check(decision["status"] == "GUARANTEE_VIOLATION", decision)
            source = call("generate_lean_definition", ref, 7)["source"].encode()
            check(source == subprocess.check_output([binary, "generate", root, "--target", "lean4"]), "Lean source drift")
            call("prove_typed_contract", {"contract_sha256": "0"*64}, 8, True)
            proof = call("prove_typed_contract", ref, 9)
            check(proof["source_sha256"] == sha256(source).hexdigest(), proof)
            check(proof["status"] in ("UNPROVED", "INCONCLUSIVE"), proof)
            if proof["status"] == "UNPROVED":
                failed = {p["property"] for p in proof["theorems"] if p["status"] == "UNPROVED"}
                check(failed == {"threshold_price", "when_discount_applies"}, proof)
            print("MCP Lean 4 checker on faulty contract:", proof["status"])
            ir = call("generate_stack_ir", ref, 10)["source"].encode()
            check(ir == subprocess.check_output([binary, "generate", root, "--target", "ir"]), "IR drift")
            call("verify_stack_ir", {"contract_sha256": "0"*64}, 11, True)
            call("verify_stack_ir", {**ref, "path": "other.ir.json"}, 12, True)
            translation = call("verify_stack_ir", ref, 13)
            check(translation["ir_sha256"] == sha256(ir).hexdigest(), translation)
            expected = "ALL_CHECKED" if proof["status"] == "UNPROVED" else "INCONCLUSIVE"
            check(translation["status"] == expected, translation)
            print("MCP translation of the same faulty rule:", translation["status"])
            generated = call("generate_go_implementation", ref, 14)
            go = subprocess.check_output([binary, "generate", root, "--target", "go"])
            check(go == generated["source"].encode(), "Go source drift")
            check(generated["ir_sha256"] == translation["ir_sha256"], generated)
            check(generated["source_sha256"] == sha256(go).hexdigest(), generated)
            call("generate_go_implementation", {"contract_sha256": "0"*64}, 15, True)
            call("verify_generated_go", {**ref, "source": "package main"}, 16, True)
            call("verify_generated_go", {"contract_sha256": "0"*64}, 17, True)
            execution = call("verify_generated_go", ref, 18)
            check(execution["source_sha256"] == generated["source_sha256"], execution)
            check(execution["status"] == "MISMATCH", execution)
            check(execution["matching_decisions"] == execution["visited"] == 1_000_001, execution)
            check(execution["scon_guarantee_violations"] == 1, execution)
            failure = execution["counterexample"]
            check(failure["input_coefficient"] == "10000" and failure["scon"] == failure["go"], failure)
            check(failure["go"]["failed_check"] == "ensures.threshold_price", failure)
            check("output_coefficient" not in failure["go"], failure)
            print("MCP generated Go reproduced the faulty rule and blocked the violation")
            sources = {"go": generated["source_sha256"]}
            for i, lang in enumerate(("typescript", "python")):
                tool = f"generate_{lang}_implementation"
                call(tool, {"contract_sha256": "0"*64}, 19 + 2*i, True)
                artifact = call(tool, ref, 20 + 2*i)
                data = subprocess.check_output([binary, "generate", root, "--target", lang])
                check(data == artifact["source"].encode(), lang + " source drift")
                check(artifact["contract_sha256"] == ref["contract_sha256"], artifact)
                check(artifact["ir_sha256"] == translation["ir_sha256"], artifact)
                sources[lang] = sha256(data).hexdigest()
                check(artifact["source_sha256"] == sources[lang], artifact)
            tool = "verify_generated_implementations"
            call(tool, {**ref, "path": "external.py"}, 23, True)
            call(tool, {"contract_sha256": "0"*64}, 24, True)
            multi = call(tool, ref, 25)
            check(multi["status"] == "MISMATCH" and multi["scon_guarantee_violations"] == 1, multi)
            check(multi["all_match_scon"] == multi["implementations_agree"] == multi["visited"] == 1_000_001, multi)
            check({t["language"]: t["source_sha256"] for t in multi["targets"]} == sources, multi)
            check(multi["counterexample"]["implementations"] == {k: failure["scon"] for k in sources}, multi)
            print("MCP cross-language execution matched all three source digests and blocked the shared bug")
            server.stdin.close()
            check(server.wait(timeout=5) == 0, "server failed")
        finally:
            if server.poll() is None:
                server.kill()
    print("Draft 3: verification, digest check and counterexample replay passed")


def main(binary):
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "test.scon"
        path.write_bytes((ROOT / "examples/discount.scon").read_bytes())
        shipping = ROOT / "examples/shipping.scon"
        with subprocess.Popen([binary, "mcp", path, shipping], text=True,
                              stdin=subprocess.PIPE, stdout=subprocess.PIPE) as server:
            try:
                digest = exercise(server, path)
                server.stdin.close()
                check(server.wait(timeout=5) == 0, "server failed")
            finally:
                if server.poll() is None:
                    server.kill()
        stale = subprocess.run([binary, "eval", "--sha256", digest, path, "10001"],
                               capture_output=True, text=True, timeout=5)
        check(stale.returncode == 2 and "ARTIFACT_ERROR" in stale.stderr, stale)
        print("MCP stdio: initialization, five tools, snapshot isolation and error cases passed")


    exercise_typed(binary)
    exercise_guarantees(binary)


if __name__ == "__main__":
    main(sys.argv[1])
