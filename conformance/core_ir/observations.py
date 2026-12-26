"""Independent reconstruction of Phase 5 trace and binding identities.

Only decode typed observations here. No model execution or inference of missing values.
"""

import re
from dataclasses import dataclass

from check import KEYWORDS, digest_bytes

NAME = r"[A-Za-z][A-Za-z0-9_]*"
MISSING = "(missing)"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def fields(text):
    """Split flat assignments, keeping commas inside a record value."""
    if text in ("-", "{}"):
        return {}
    result = {}
    start = depth = 0
    for i, ch in enumerate(text + ","):
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
        elif ch == "," and depth == 0:
            key, eq, value = text[start:i].partition("=")
            key = key.strip()
            require(eq and key not in result, "missing or duplicate assignment")
            result[key] = value.strip()
            start = i + 1
        require(0 <= depth <= 1, "unbalanced record")
    require(depth == 0, "unterminated record")
    return result


def value(text, domain, types):
    kind = domain["kind"]
    if kind == "unit":
        require(text in ("", "()", "Unit"), "invalid Unit")
        return "(unit)"
    if kind == "boolean":
        require(text in ("true", "false"), "invalid Bool")
        return f"(bool {text})"
    if kind == "interval":
        require(re.fullmatch(r"0|-?[1-9][0-9]*", text), "invalid integer")
        return f"(int {text})"
    name = domain["name"]
    decl = types[name]
    if decl["kind"] == "enum":
        case = text.removeprefix(name + ".")
        require(case in decl["cases"], "invalid enum")
        return f"(enum_value {name} {case})"
    if text.startswith(name + "{"):
        text = text[len(name):]
    if text.startswith("{") and text.endswith("}"):
        text = text[1:-1]
    parts = fields(text)
    schema = dict(decl["fields"])
    require(parts.keys() == schema.keys(), "invalid record fields")
    body = "".join(f" (field {k} {value(parts[k], schema[k], types)})" for k in sorted(parts))
    return f"(record {name}{body})"


def parameters(text, schema, types, state=False):
    if text == "?":
        return MISSING
    data = fields(text)
    require(data.keys() <= schema.keys(), "unexpected field")
    if state:
        require(data or not schema, "unexpected empty state")
    kind, tag = ("state", "field") if state else ("inputs", "arg")
    entries = []
    for k in sorted(schema if state else data):
        v = value(data[k], schema[k], types) if k in data else MISSING
        entries.append(f" ({tag} {k} {v})")
    return f"({kind}{''.join(entries)})"


def response(text, domain, types):
    if text == "?":
        return MISSING
    if text == "Failed":
        return "(failed)"
    if text.startswith("Excluded:"):
        key = text.removeprefix("Excluded:").strip()
        require(re.fullmatch(rf"(assume|requires)\.{NAME}", key)
                and key.split(".")[1] not in KEYWORDS, "invalid exclusion")
        return f'(excluded "{key}")'
    if text == "Ok":
        text = "Ok()"
    require(text.startswith("Ok(") and text.endswith(")"), "invalid response")
    return f"(ok {value(text[3:-1].strip(), domain, types)})"


@dataclass(frozen=True)
class Step:
    index: int
    pre: str
    feature: str
    inputs: str
    reply: str
    post: str

    def canonical(self):
        return (f' (step {self.index} {self.pre} "{self.feature}" '
                f'{self.inputs} {self.reply} {self.post})')


def observations(raw, unit, core):
    text = raw.decode("utf-8").replace("\r\n", "\n")
    require("\r" not in text and "\0" not in text, "invalid trace text")
    lines = [line.strip() for line in text.split("\n")]
    lines = [line for line in lines if line and not line.startswith(("#", "//"))]
    require(len(lines) >= 2 and lines[0] == "scon-trace 0.1", "missing trace header")
    binding = lines[1].split()
    require(lines[1].startswith("binding ") and len(binding) in (2, 3)
            and re.fullmatch(r"[A-Za-z0-9_.:/-]+", binding[1]), "bad binding")
    pinned = len(binding) == 3
    require(not pinned or binding[2] == core, "wrong binding pin")
    name = unit["name"]
    node = f'(binding "0.1" "{binding[1]}" "{name}" "{core}" {str(pinned).lower()})'
    binding_id = digest_bytes("scon/binding/0.1", node)
    decls = unit["decls"]
    types = {d["name"]: d for d in decls if d["kind"] in ("enum", "record")}
    state = {d["name"]: d["domain"] for d in decls if d["kind"] == "state"}
    features = {d["name"]: d for d in decls if d["kind"] == "feature"}
    steps = []
    for line in lines[2:]:
        index, pre, feat, inputs, reply, post = [part.strip() for part in line.split("|")]
        require(re.fullmatch(r"[+-]?[0-9]+", index), "invalid trace index")
        digits = index.lstrip("+-").lstrip("0") or "0"
        require(len(digits) <= 19 and int(digits) < 2**63 and
                (not index.startswith("-") or digits == "0"), "invalid trace index")
        require(feat in features, "unknown feature")
        f = features[feat]
        steps.append(Step(int(digits), parameters(pre, state, types, True), feat,
                          parameters(inputs, dict(f["inputs"]), types),
                          response(reply, f["result_type"], types),
                          parameters(post, state, types, True)))
    body = "".join(step.canonical() for step in steps)
    trace_id = digest_bytes("scon/trace/0.1", f'(trace "0.1" {binding_id} (steps{body}))')
    return binding_id, trace_id, steps
