"""Independent zero-JSON Phase 2 verifier for SIP 0003 native syntax and Core IR.

This reference frontend parses SCON 0.1 native source directly into an in-memory
Core IR tree, checks static binding/type/phase/frame rules, serializes canonical
Core bytes and verifies expression and full-system SHA-256 digests without any
JSON codec or external dependencies.
"""

from dataclasses import dataclass
import hashlib
import re
import sys

KEYWORDS = frozenset({
    "Bool", "Int", "and", "assume", "changes", "div_floor", "else", "ensures",
    "enum", "false", "feature", "if", "invariant", "next", "not", "or", "post",
    "pre", "record", "relation", "requires", "result", "rule", "scon", "state",
    "step", "system", "then", "true", "unchanged",
})

OPERAND_END_KINDS = frozenset({
    "NAME", "INT", "true", "false", "result", ")", "}",
})

MULTI_OPS = ("<=>", "=>", "==", "!=", "<=", ">=", "..", "->")
SINGLE_OPS = frozenset("<>+-*:=,.()[]{}")


class ResourceLimit(RuntimeError):
    """An unsupported reader workload, distinct from an invalid contract."""


class SconError(ValueError):
    """Lexical, syntax, binding, type, phase or frame error."""


@dataclass(frozen=True)
class Token:
    kind: str
    text: str
    line: int
    col: int


def tokenize(raw: bytes) -> list[Token]:
    if raw.startswith(b"\xef\xbb\xbf"):
        raise SconError("UTF-8 BOM is rejected")
    if b"\x00" in raw:
        raise SconError("NUL byte is rejected")
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise SconError(f"invalid UTF-8: {exc}") from exc

    tokens: list[Token] = []
    i = 0
    n = len(text)
    line = 1
    col = 1
    prev_sig: str | None = None

    while i < n:
        if len(tokens) > 65536:
            raise ResourceLimit("UNSUPPORTED: token budget exceeded")
        ch = text[i]
        if ch in (" ", "\t"):
            i += 1
            col += 1
            continue
        if ch == "\r":
            if i + 1 < n and text[i + 1] == "\n":
                tokens.append(Token("NL", "\n", line, col))
                i += 2
                line += 1
                col = 1
                continue
            raise SconError(f"{line}:{col}: lone carriage return is rejected")
        if ch == "\n":
            tokens.append(Token("NL", "\n", line, col))
            i += 1
            line += 1
            col = 1
            continue
        if ch == "/" and i + 1 < n and text[i + 1] == "/":
            i += 2
            col += 2
            while i < n and text[i] not in ("\n", "\r"):
                i += 1
                col += 1
            continue

        # Context-sensitive minus and signed integer literals
        if ch == "-":
            if i + 1 < n and text[i + 1] == ">":
                tokens.append(Token("->", "->", line, col))
                prev_sig = "->"
                i += 2
                col += 2
                continue
            if prev_sig in OPERAND_END_KINDS:
                tokens.append(Token("-", "-", line, col))
                prev_sig = "-"
                i += 1
                col += 1
                continue
            # Non-operand position: must be a canonical negative integer literal
            if i + 1 < n and text[i + 1] == "0":
                raise SconError(f"{line}:{col}: negative zero is rejected")
            if i + 1 < n and "1" <= text[i + 1] <= "9":
                start = i
                start_col = col
                i += 2
                col += 2
                while i < n and "0" <= text[i] <= "9":
                    i += 1
                    col += 1
                lit = text[start:i]
                tokens.append(Token("INT", lit, line, start_col))
                prev_sig = "INT"
                continue
            raise SconError(f"{line}:{col}: unary minus is not allowed")

        # Non-negative integer literal or version token (e.g. 0.1)
        if "0" <= ch <= "9":
            start = i
            start_col = col
            if prev_sig == "scon":
                m = re.match(r"[0-9]+\.[0-9]+", text[i:])
                if m:
                    ver = m.group(0)
                    tokens.append(Token("VERSION", ver, line, start_col))
                    prev_sig = "VERSION"
                    i += len(ver)
                    col += len(ver)
                    continue
            while i < n and "0" <= text[i] <= "9":
                i += 1
                col += 1
            lit = text[start:i]
            if len(lit) > 1 and lit[0] == "0":
                raise SconError(f"{line}:{start_col}: leading zero in integer literal")
            tokens.append(Token("INT", lit, line, start_col))
            prev_sig = "INT"
            continue

        # Identifiers and keywords
        if ("a" <= ch <= "z") or ("A" <= ch <= "Z"):
            start = i
            start_col = col
            i += 1
            col += 1
            while i < n and (
                ("a" <= text[i] <= "z")
                or ("A" <= text[i] <= "Z")
                or ("0" <= text[i] <= "9")
                or text[i] == "_"
            ):
                i += 1
                col += 1
            word = text[start:i]
            kind = word if word in KEYWORDS else "NAME"
            tokens.append(Token(kind, word, line, start_col))
            prev_sig = kind
            continue

        # Longest-match operators
        matched = None
        for op in MULTI_OPS:
            if text.startswith(op, i):
                matched = op
                break
        if matched:
            tokens.append(Token(matched, matched, line, col))
            prev_sig = matched
            i += len(matched)
            col += len(matched)
            continue

        if ch in SINGLE_OPS:
            tokens.append(Token(ch, ch, line, col))
            prev_sig = ch
            i += 1
            col += 1
            continue

        raise SconError(f"{line}:{col}: unexpected character {ch!r}")

    if len(tokens) > 65536:
        raise ResourceLimit("UNSUPPORTED: token budget exceeded")
    tokens.append(Token("EOF", "", line, col))
    return tokens


class Parser:
    def __init__(self, tokens: list[Token]):
        self.tokens = tokens
        self.pos = 0
        self.ignore_nl_depth = 0

    def _skip_ignored_nl(self):
        if self.ignore_nl_depth > 0:
            while self.tokens[self.pos].kind == "NL":
                self.pos += 1

    def peek(self, offset: int = 0) -> Token:
        self._skip_ignored_nl()
        idx = self.pos
        if offset == 0:
            return self.tokens[idx]
        seen = 0
        while idx < len(self.tokens) - 1:
            idx += 1
            if self.ignore_nl_depth > 0 and self.tokens[idx].kind == "NL":
                continue
            seen += 1
            if seen == offset:
                return self.tokens[idx]
        return self.tokens[-1]

    def eat(self, kind: str) -> Token:
        tok = self.peek()
        if tok.kind != kind:
            raise SconError(
                f"{tok.line}:{tok.col}: expected {kind!r}, got {tok.kind!r} ({tok.text!r})"
            )
        self.pos += 1
        return tok

    def skip_lines(self):
        while self.tokens[self.pos].kind == "NL":
            self.pos += 1

    def eat_end(self):
        tok = self.tokens[self.pos]
        if tok.kind == "NL":
            self.skip_lines()
            return
        if tok.kind == "}":
            return
        raise SconError(
            f"{tok.line}:{tok.col}: expected newline or '}}' to terminate item, got {tok.kind!r}"
        )

    def parse_unit(self) -> dict:
        self.skip_lines()
        if self.peek().kind != "scon":
            tok = self.peek()
            raise SconError(f"{tok.line}:{tok.col}: missing native 'scon' version header")
        self.eat("scon")
        ver = self.eat("VERSION").text
        if ver != "0.1":
            raise SconError(f"unsupported scon version {ver!r}")
        if self.tokens[self.pos].kind != "NL":
            tok = self.tokens[self.pos]
            raise SconError(f"{tok.line}:{tok.col}: newline required after version header")
        self.skip_lines()

        self.eat("system")
        sys_name = self.eat("NAME").text
        self.eat("{")
        self.skip_lines()

        decls = []
        while self.peek().kind != "}":
            decls.append(self.parse_declaration())
            self.eat_end()
        if not decls:
            raise SconError("system must contain at least one declaration")
        self.eat("}")
        self.skip_lines()
        self.eat("EOF")
        return {"version": ver, "name": sys_name, "decls": decls}

    def parse_declaration(self) -> dict:
        k = self.peek().kind
        if k == "enum":
            return self.parse_enum()
        if k == "record":
            return self.parse_record()
        if k == "state":
            return self.parse_state()
        if k == "rule":
            return self.parse_rule()
        if k in ("invariant", "step"):
            return self.parse_invariant()
        if k in ("relation", "feature"):
            return self.parse_feature()
        tok = self.peek()
        raise SconError(f"{tok.line}:{tok.col}: unexpected declaration starting with {tok.kind!r}")

    def parse_enum(self) -> dict:
        self.eat("enum")
        name = self.eat("NAME").text
        self.eat("{")
        self.ignore_nl_depth += 1
        try:
            cases = [self.eat("NAME").text]
            while self.peek().kind == ",":
                self.eat(",")
                cases.append(self.eat("NAME").text)
            self.eat("}")
        finally:
            self.ignore_nl_depth -= 1
        return {"kind": "enum", "name": name, "cases": cases}

    def parse_record(self) -> dict:
        self.eat("record")
        name = self.eat("NAME").text
        self.eat("{")
        self.ignore_nl_depth += 1
        try:
            fields = [self.parse_field()]
            while self.peek().kind == ",":
                self.eat(",")
                fields.append(self.parse_field())
            self.eat("}")
        finally:
            self.ignore_nl_depth -= 1
        return {"kind": "record", "name": name, "fields": fields}

    def parse_field(self) -> tuple[str, dict]:
        name = self.eat("NAME").text
        self.eat(":")
        dom = self.parse_domain()
        return (name, dom)

    def parse_domain(self) -> dict:
        k = self.peek().kind
        if k == "Bool":
            self.eat("Bool")
            return {"kind": "boolean"}
        if k == "Int":
            self.eat("Int")
            self.eat("[")
            self.ignore_nl_depth += 1
            try:
                lo = self.eat("INT").text
                self.eat("..")
                hi = self.eat("INT").text
                self.eat("]")
            finally:
                self.ignore_nl_depth -= 1
            return {"kind": "interval", "lo": lo, "hi": hi}
        if k == "NAME":
            return {"kind": "named", "name": self.eat("NAME").text}
        tok = self.peek()
        raise SconError(f"{tok.line}:{tok.col}: expected domain, got {tok.kind!r}")

    def parse_carrier(self) -> dict:
        k = self.peek().kind
        if k == "Bool":
            self.eat("Bool")
            return {"kind": "boolean"}
        if k == "Int":
            self.eat("Int")
            return {"kind": "integer"}
        if k == "NAME":
            return {"kind": "named", "name": self.eat("NAME").text}
        tok = self.peek()
        raise SconError(f"{tok.line}:{tok.col}: expected carrier, got {tok.kind!r}")

    def parse_state(self) -> dict:
        self.eat("state")
        name, dom = self.parse_field()
        self.eat("=")
        expr = self.parse_expr()
        return {"kind": "state", "name": name, "domain": dom, "expr": expr}

    def parse_rule(self) -> dict:
        self.eat("rule")
        name = self.eat("NAME").text
        self.eat("(")
        self.ignore_nl_depth += 1
        try:
            formals = []
            if self.peek().kind != ")":
                formals.append(self.parse_formal())
                while self.peek().kind == ",":
                    self.eat(",")
                    formals.append(self.parse_formal())
            self.eat(")")
        finally:
            self.ignore_nl_depth -= 1
        self.eat("->")
        carrier = self.parse_carrier()
        self.eat("=")
        body = self.parse_expr()
        return {"kind": "rule", "name": name, "formals": formals, "carrier": carrier, "body": body}

    def parse_formal(self) -> tuple[str, dict]:
        name = self.eat("NAME").text
        self.eat(":")
        carrier = self.parse_carrier()
        return (name, carrier)

    def parse_invariant(self) -> dict:
        kind = self.peek().kind
        self.eat(kind)
        label = self.eat("NAME").text
        self.eat(":")
        expr = self.parse_expr()
        return {"kind": kind, "label": label, "expr": expr}

    def parse_feature(self) -> dict:
        is_relation = False
        if self.peek().kind == "relation":
            self.eat("relation")
            is_relation = True
        self.eat("feature")
        name = self.eat("NAME").text
        self.eat("(")
        self.ignore_nl_depth += 1
        try:
            inputs = []
            if self.peek().kind != ")":
                inputs.append(self.parse_field())
                while self.peek().kind == ",":
                    self.eat(",")
                    inputs.append(self.parse_field())
            self.eat(")")
        finally:
            self.ignore_nl_depth -= 1
        result_type = {"kind": "unit"}
        if self.peek().kind == "->":
            self.eat("->")
            result_type = self.parse_domain()
        self.eat("{")
        self.skip_lines()
        items = []
        while self.peek().kind != "}":
            items.append(self.parse_item())
            self.eat_end()
        if not items:
            raise SconError(f"feature {name!r} must contain at least one item")
        self.eat("}")
        return {
            "kind": "feature",
            "relation": is_relation,
            "name": name,
            "inputs": inputs,
            "result_type": result_type,
            "items": items,
        }

    def parse_item(self) -> dict:
        k = self.peek().kind
        if k in ("assume", "requires", "ensures"):
            self.eat(k)
            label = self.eat("NAME").text
            self.eat(":")
            expr = self.parse_expr()
            return {"kind": k, "label": label, "expr": expr}
        if k == "next":
            self.eat("next")
            field = self.eat("NAME").text
            self.eat("=")
            expr = self.parse_expr()
            return {"kind": "next", "name": field, "expr": expr}
        if k == "result":
            self.eat("result")
            self.eat("=")
            expr = self.parse_expr()
            return {"kind": "result", "expr": expr}
        if k in ("changes", "unchanged"):
            self.eat(k)
            names = [self.eat("NAME").text]
            while self.peek().kind == ",":
                self.eat(",")
                names.append(self.eat("NAME").text)
            return {"kind": k, "names": names}
        tok = self.peek()
        raise SconError(f"{tok.line}:{tok.col}: unexpected feature item {tok.kind!r}")

    def parse_expr(self) -> dict:
        if self.peek().kind == "if":
            self.eat("if")
            cond = self.parse_iff()
            self.eat("then")
            yes = self.parse_iff()
            self.eat("else")
            no = self.parse_iff()
            return {"kind": "if", "cond": cond, "yes": yes, "no": no}
        return self.parse_iff()

    def parse_iff(self) -> dict:
        left = self.parse_implication()
        if self.peek().kind == "<=>":
            self.eat("<=>")
            right = self.parse_implication()
            if self.peek().kind == "<=>":
                tok = self.peek()
                raise SconError(f"{tok.line}:{tok.col}: '<=>' cannot be chained")
            return {"kind": "iff", "a": left, "b": right}
        return left

    def parse_implication(self) -> dict:
        left = self.parse_disjunction()
        if self.peek().kind == "=>":
            self.eat("=>")
            right = self.parse_implication()
            return {"kind": "implies", "a": left, "b": right}
        return left

    def parse_disjunction(self) -> dict:
        node = self.parse_conjunction()
        while self.peek().kind == "or":
            self.eat("or")
            node = {"kind": "or", "a": node, "b": self.parse_conjunction()}
        return node

    def parse_conjunction(self) -> dict:
        node = self.parse_comparison()
        while self.peek().kind == "and":
            self.eat("and")
            node = {"kind": "and", "a": node, "b": self.parse_comparison()}
        return node

    def parse_comparison(self) -> dict:
        left = self.parse_sum()
        if self.peek().kind in ("==", "!=", "<", "<=", ">", ">="):
            op = self.eat(self.peek().kind).kind
            right = self.parse_sum()
            if self.peek().kind in ("==", "!=", "<", "<=", ">", ">="):
                tok = self.peek()
                raise SconError(f"{tok.line}:{tok.col}: comparisons cannot be chained")
            return {"kind": "cmp", "op": op, "a": left, "b": right}
        return left

    def parse_sum(self) -> dict:
        node = self.parse_product()
        while self.peek().kind in ("+", "-"):
            op = self.eat(self.peek().kind).kind
            node = {"kind": "add" if op == "+" else "sub", "a": node, "b": self.parse_product()}
        return node

    def parse_product(self) -> dict:
        left = self.parse_unary()
        if self.peek().kind == "*":
            self.eat("*")
            right = self.parse_unary()
            if self.peek().kind == "*":
                tok = self.peek()
                raise SconError(f"{tok.line}:{tok.col}: multiplication cannot be chained")
            return {"kind": "mul", "a": left, "b": right}
        return left

    def parse_unary(self) -> dict:
        if self.peek().kind == "not":
            self.eat("not")
            return {"kind": "not", "p": self.parse_unary()}
        return self.parse_projection()

    def parse_projection(self) -> dict:
        node = self.parse_atom()
        while self.peek().kind == ".":
            self.eat(".")
            field = self.eat("NAME").text
            node = {"kind": "dot", "target": node, "field": field}
        return node

    def parse_atom(self) -> dict:
        tok = self.peek()
        if tok.kind == "INT":
            self.eat("INT")
            return {"kind": "int", "value": tok.text}
        if tok.kind in ("true", "false"):
            self.eat(tok.kind)
            return {"kind": "bool", "value": tok.kind}
        if tok.kind == "result":
            self.eat("result")
            return {"kind": "result"}
        if tok.kind in ("pre", "post"):
            self.eat(tok.kind)
            self.eat(".")
            field = self.eat("NAME").text
            return {"kind": tok.kind, "name": field}
        if tok.kind == "div_floor":
            self.eat("div_floor")
            self.eat("(")
            self.ignore_nl_depth += 1
            try:
                dividend = self.parse_expr()
                self.eat(",")
                divisor = self.eat("INT").text
                self.eat(")")
            finally:
                self.ignore_nl_depth -= 1
            return {"kind": "div_floor", "a": dividend, "d": divisor}
        if tok.kind == "(":
            self.eat("(")
            self.ignore_nl_depth += 1
            try:
                inner = self.parse_expr()
                self.eat(")")
            finally:
                self.ignore_nl_depth -= 1
            return {"kind": "paren", "inner": inner}
        if tok.kind == "NAME":
            name = self.eat("NAME").text
            if self.peek().kind == "(":
                self.eat("(")
                self.ignore_nl_depth += 1
                try:
                    args = []
                    if self.peek().kind != ")":
                        args.append(self.parse_expr())
                        while self.peek().kind == ",":
                            self.eat(",")
                            args.append(self.parse_expr())
                    self.eat(")")
                finally:
                    self.ignore_nl_depth -= 1
                return {"kind": "call", "name": name, "args": args}
            if self.peek().kind == "{":
                self.eat("{")
                self.ignore_nl_depth += 1
                try:
                    entries = [self.parse_entry()]
                    while self.peek().kind == ",":
                        self.eat(",")
                        entries.append(self.parse_entry())
                    self.eat("}")
                finally:
                    self.ignore_nl_depth -= 1
                return {"kind": "construct", "type_name": name, "entries": entries}
            return {"kind": "ident", "name": name}
        raise SconError(f"{tok.line}:{tok.col}: unexpected token {tok.kind!r} ({tok.text!r})")

    def parse_entry(self) -> tuple[str, dict]:
        name = self.eat("NAME").text
        self.eat("=")
        expr = self.parse_expr()
        return (name, expr)


def elaborate_unit(raw: bytes) -> str:
    """Parse, validate and return canonical Core IR bytes for a full SCON 0.1 unit."""
    if len(raw) > 4 << 20:
        raise ResourceLimit("UNSUPPORTED: source byte budget exceeded")
    try:
        return _elaborate(raw)
    except RecursionError as exc:
        raise ResourceLimit("UNSUPPORTED: reader recursion limit") from exc


def _elaborate(raw: bytes) -> str:
    ast = Parser(tokenize(raw)).parse_unit()
    sys_name = ast["name"]
    version = ast["version"]

    # Pass 1: collect top-level namespaces and check uniqueness
    sys_names: set[str] = set()
    enums: dict[str, list[str]] = {}
    records: dict[str, dict[str, dict]] = {}
    states: dict[str, dict] = {}
    rules: dict[str, dict] = {}
    invariants: dict[str, dict] = {}
    steps: dict[str, dict] = {}
    features: dict[str, dict] = {}
    sys_claim_labels: set[str] = set()

    def register_sys(name: str):
        if name in sys_names:
            raise SconError(f"duplicate system-level declaration {name!r}")
        sys_names.add(name)

    for decl in ast["decls"]:
        k = decl["kind"]
        if k == "enum":
            register_sys(decl["name"])
            if len(set(decl["cases"])) != len(decl["cases"]):
                raise SconError(f"duplicate case in enum {decl['name']!r}")
            enums[decl["name"]] = sorted(decl["cases"])
        elif k == "record":
            register_sys(decl["name"])
            fmap: dict[str, dict] = {}
            for fname, fdom in decl["fields"]:
                if fname in fmap:
                    raise SconError(f"duplicate field {fname!r} in record {decl['name']!r}")
                fmap[fname] = fdom
            records[decl["name"]] = fmap
        elif k == "state":
            register_sys(decl["name"])
            states[decl["name"]] = decl
        elif k == "rule":
            register_sys(decl["name"])
            rules[decl["name"]] = decl
        elif k in ("invariant", "step"):
            label = decl["label"]
            if label in sys_claim_labels:
                raise SconError(f"duplicate system invariant/step label {label!r}")
            sys_claim_labels.add(label)
            (invariants if k == "invariant" else steps)[label] = decl
        elif k == "feature":
            register_sys(decl["name"])
            features[decl["name"]] = decl

    if not features:
        raise SconError("system must declare at least one feature")

    def check_domain(dom: dict, scalar_only: bool = False) -> tuple[str, str]:
        """Validate domain and return (carrier, canonical_domain_bytes)."""
        k = dom["kind"]
        if k == "boolean":
            return ("Bool", "(boolean)")
        if k == "interval":
            # Compare canonical decimals without Python's int/string digit limit.
            lo, hi = dom["lo"], dom["hi"]
            if lo.startswith("-") != hi.startswith("-"):
                inverted = hi.startswith("-")
            elif lo.startswith("-"):
                inverted = (len(lo), lo) < (len(hi), hi)
            else:
                inverted = (len(lo), lo) > (len(hi), hi)
            if inverted:
                raise SconError(f"inverted interval [{lo}..{hi}]")
            return ("Int", f"(interval {dom['lo']} {dom['hi']})")
        if k == "named":
            tname = dom["name"]
            if tname in enums:
                return (f"Enum:{tname}", f"(named {tname})")
            if tname in records:
                if scalar_only:
                    raise SconError(f"nested record field type {tname!r} is forbidden")
                return (f"Record:{tname}", f"(named {tname})")
            raise SconError(f"unknown domain type {tname!r}")
        raise SconError(f"invalid domain {dom!r}")

    def check_carrier(car: dict) -> tuple[str, str]:
        k = car["kind"]
        if k == "boolean":
            return ("Bool", "(boolean)")
        if k == "integer":
            return ("Int", "(integer)")
        if k == "named":
            tname = car["name"]
            if tname in enums:
                return (f"Enum:{tname}", f"(named {tname})")
            raise SconError(f"rule carrier {tname!r} must be scalar (Bool, Int or enum)")
        raise SconError(f"invalid carrier {car!r}")

    # Validate record fields (scalar domains only)
    record_field_carriers: dict[str, dict[str, str]] = {}
    record_ir: dict[str, str] = {}
    for rname, fmap in records.items():
        fc: dict[str, str] = {}
        parts = []
        for fname in sorted(fmap):
            carrier, dom_bytes = check_domain(fmap[fname], scalar_only=True)
            fc[fname] = carrier
            parts.append(f"(field {fname} {dom_bytes})")
        record_field_carriers[rname] = fc
        record_ir[rname] = f"(record {rname} (fields {' '.join(parts)}))"

    enum_ir: dict[str, str] = {
        ename: f"(enum {ename} (cases {' '.join(cases)}))"
        for ename, cases in enums.items()
    }

    # Validate state domains
    state_carriers: dict[str, str] = {}
    state_dom_bytes: dict[str, str] = {}
    for sname, sdecl in states.items():
        carrier, dom_bytes = check_domain(sdecl["domain"])
        state_carriers[sname] = carrier
        state_dom_bytes[sname] = dom_bytes

    # Validate rule signatures (no shadowing of system declarations)
    rule_sigs: dict[str, tuple[list[tuple[str, str, str]], str, str]] = {}
    for rname, rdecl in rules.items():
        seen_params: set[str] = set()
        formals_info = []
        for pname, pcar in rdecl["formals"]:
            if pname in sys_names:
                raise SconError(f"rule parameter {pname!r} shadows system declaration")
            if pname in seen_params:
                raise SconError(f"duplicate parameter {pname!r} in rule {rname!r}")
            seen_params.add(pname)
            car, car_bytes = check_carrier(pcar)
            formals_info.append((pname, car, car_bytes))
        ret_car, ret_bytes = check_carrier(rdecl["carrier"])
        rule_sigs[rname] = (formals_info, ret_car, ret_bytes)

    # Check rule call graph is acyclic
    def collect_calls(expr: dict, out: set[str]):
        k = expr["kind"]
        if k == "call":
            out.add(expr["name"])
            for a in expr["args"]:
                collect_calls(a, out)
        elif k in ("if",):
            collect_calls(expr["cond"], out)
            collect_calls(expr["yes"], out)
            collect_calls(expr["no"], out)
        elif k in ("iff", "implies", "or", "and", "cmp", "add", "sub", "mul"):
            collect_calls(expr["a"], out)
            collect_calls(expr["b"], out)
        elif k == "not":
            collect_calls(expr["p"], out)
        elif k == "dot":
            collect_calls(expr["target"], out)
        elif k == "div_floor":
            collect_calls(expr["a"], out)
        elif k == "paren":
            collect_calls(expr["inner"], out)
        elif k == "construct":
            for _, ev in expr["entries"]:
                collect_calls(ev, out)

    rule_deps: dict[str, set[str]] = {}
    for rname, rdecl in rules.items():
        deps: set[str] = set()
        collect_calls(rdecl["body"], deps)
        rule_deps[rname] = deps

    visiting: set[str] = set()
    visited: set[str] = set()

    def dfs(rname: str):
        if rname in visiting:
            raise SconError(f"cyclic rule dependency involving {rname!r}")
        if rname in visited:
            return
        visiting.add(rname)
        for dep in rule_deps.get(rname, ()):
            if dep in rules:
                dfs(dep)
        visiting.remove(rname)
        visited.add(rname)

    for rname in rules:
        dfs(rname)

    # Bound repeated rule expansion separately from validity. Count all
    # branches and charge rule bodies once per call, without copying trees.
    remaining = 100_000

    def charge(node: dict, depth: int = 1):
        nonlocal remaining
        remaining -= 1
        if remaining < 0 or depth > 128:
            raise ResourceLimit("UNSUPPORTED: expression depth or expansion limit")
        for value in node.values():
            if isinstance(value, dict):
                charge(value, depth + 1)
        for arg in node.get("args", ()):
            charge(arg, depth + 1)
        for _, value in node.get("entries", ()):
            charge(value, depth + 1)
        if node["kind"] == "call" and node["name"] in rules:
            charge(rules[node["name"]]["body"], depth + 1)

    for decl in ast["decls"]:
        if "body" in decl:
            charge(decl["body"])
        if "expr" in decl:
            charge(decl["expr"])
        for item in decl.get("items", ()):
            if "expr" in item:
                charge(item["expr"])

    def check_expr(
        expr: dict,
        params: dict[str, str],
        allow_current: bool = False,
        allow_pre: bool = False,
        allow_post: bool = False,
        result_carrier: str | None = None,
    ) -> tuple[str, str, bool]:
        """Return (carrier, canonical_bytes, is_direct_mul)."""
        k = expr["kind"]
        if k == "paren":
            c, b, is_mul = check_expr(
                expr["inner"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            return (c, b, is_mul)
        if k == "int":
            return ("Int", f"(int {expr['value']})", False)
        if k == "bool":
            return ("Bool", f"(bool {expr['value']})", False)
        if k == "result":
            if result_carrier is None:
                raise SconError("'result' is not in scope here")
            return (result_carrier, "(result)", False)
        if k == "pre":
            if not allow_pre:
                raise SconError(f"'pre.{expr['name']}' is not in scope here")
            if expr["name"] not in state_carriers:
                raise SconError(f"unknown state field {expr['name']!r}")
            return (state_carriers[expr["name"]], f"(pre {expr['name']})", False)
        if k == "post":
            if not allow_post:
                raise SconError(f"'post.{expr['name']}' is not in scope here")
            if expr["name"] not in state_carriers:
                raise SconError(f"unknown state field {expr['name']!r}")
            return (state_carriers[expr["name"]], f"(post {expr['name']})", False)
        if k == "ident":
            name = expr["name"]
            if name in params:
                return (params[name], f"(param {name})", False)
            if allow_current and name in state_carriers:
                return (state_carriers[name], f"(current {name})", False)
            raise SconError(f"unbound identifier {name!r}")
        if k == "dot":
            target = expr["target"]
            field = expr["field"]
            if target["kind"] == "ident" and target["name"] in enums:
                ename = target["name"]
                if field not in enums[ename]:
                    raise SconError(f"unknown case {field!r} on enum {ename!r}")
                return (f"Enum:{ename}", f"(enum_value {ename} {field})", False)
            tcar, tbytes, _ = check_expr(
                target, params, allow_current, allow_pre, allow_post, result_carrier
            )
            if not tcar.startswith("Record:"):
                raise SconError(f"cannot project '.{field}' from non-record carrier {tcar}")
            rname = tcar.removeprefix("Record:")
            if field not in record_field_carriers[rname]:
                raise SconError(f"unknown field {field!r} on record {rname!r}")
            return (record_field_carriers[rname][field], f"(project {tbytes} {field})", False)
        if k == "construct":
            rname = expr["type_name"]
            if rname not in record_field_carriers:
                raise SconError(f"unknown record type {rname!r}")
            expected_fields = record_field_carriers[rname]
            supplied: dict[str, str] = {}
            for fname, fexpr in expr["entries"]:
                if fname in supplied:
                    raise SconError(f"duplicate field {fname!r} in record constructor {rname!r}")
                if fname not in expected_fields:
                    raise SconError(f"unknown field {fname!r} in record constructor {rname!r}")
                fcar, fbytes, _ = check_expr(
                    fexpr, params, allow_current, allow_pre, allow_post, result_carrier
                )
                if fcar != expected_fields[fname]:
                    raise SconError(
                        f"field {fname!r} of {rname!r} expects {expected_fields[fname]}, got {fcar}"
                    )
                supplied[fname] = fbytes
            if set(supplied) != set(expected_fields):
                missing = sorted(set(expected_fields) - set(supplied))
                raise SconError(f"missing fields {missing} in record constructor {rname!r}")
            entries_ir = " ".join(f"(entry {fn} {supplied[fn]})" for fn in sorted(supplied))
            return (f"Record:{rname}", f"(construct {rname} (entries {entries_ir}))", False)
        if k == "call":
            rname = expr["name"]
            if rname not in rule_sigs:
                raise SconError(f"unknown rule {rname!r}")
            formals_info, ret_car, _ = rule_sigs[rname]
            if len(expr["args"]) != len(formals_info):
                raise SconError(f"rule {rname!r} expects {len(formals_info)} args, got {len(expr['args'])}")
            arg_bytes = []
            for aexpr, (pname, pcar, _) in zip(expr["args"], formals_info):
                acar, abytes, _ = check_expr(
                    aexpr, params, allow_current, allow_pre, allow_post, result_carrier
                )
                if acar != pcar:
                    raise SconError(f"arg for {rname}.{pname} expects {pcar}, got {acar}")
                arg_bytes.append(abytes)
            args_str = (" " + " ".join(arg_bytes)) if arg_bytes else ""
            return (ret_car, f"(call {rname} (arguments{args_str}))", False)
        if k == "div_floor":
            d_val = expr["d"]
            if d_val == "0" or d_val.startswith("-"):
                raise SconError(f"div_floor divisor must be strictly positive, got {d_val}")
            acar, abytes, _ = check_expr(
                expr["a"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if acar != "Int":
                raise SconError(f"div_floor dividend must be Int, got {acar}")
            return ("Int", f"(div_floor {abytes} {expr['d']})", False)
        if k in ("add", "sub"):
            acar, abytes, _ = check_expr(
                expr["a"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            bcar, bbytes, _ = check_expr(
                expr["b"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if acar != "Int" or bcar != "Int":
                raise SconError(f"{k} requires Int operands, got {acar} and {bcar}")
            return ("Int", f"({k} {abytes} {bbytes})", False)
        if k == "mul":
            def unwrap_int_lit(node: dict) -> str | None:
                while node["kind"] == "paren":
                    node = node["inner"]
                return node["value"] if node["kind"] == "int" else None

            left_lit = unwrap_int_lit(expr["a"])
            right_lit = unwrap_int_lit(expr["b"])
            acar, abytes, a_mul = check_expr(
                expr["a"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            bcar, bbytes, b_mul = check_expr(
                expr["b"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if acar != "Int" or bcar != "Int":
                raise SconError(f"multiplication requires Int operands, got {acar} and {bcar}")
            if a_mul or b_mul:
                raise SconError("directly nested literal multiplication is forbidden")
            if left_lit is None and right_lit is None:
                raise SconError("multiplication requires at least one integer literal operand")
            if left_lit is not None:
                return ("Int", f"(mul_const {left_lit} {bbytes})", True)
            return ("Int", f"(mul_const {right_lit} {abytes})", True)
        if k == "not":
            pcar, pbytes, _ = check_expr(
                expr["p"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if pcar != "Bool":
                raise SconError(f"'not' requires Bool, got {pcar}")
            return ("Bool", f"(not {pbytes})", False)
        if k in ("and", "or"):
            acar, abytes, _ = check_expr(
                expr["a"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            bcar, bbytes, _ = check_expr(
                expr["b"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if acar != "Bool" or bcar != "Bool":
                raise SconError(f"{k!r} requires Bool operands")
            return ("Bool", f"({k} {abytes} {bbytes})", False)
        if k == "implies":
            acar, abytes, _ = check_expr(
                expr["a"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            bcar, bbytes, _ = check_expr(
                expr["b"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if acar != "Bool" or bcar != "Bool":
                raise SconError("'=>' requires Bool operands")
            return ("Bool", f"(if {abytes} {bbytes} (bool true))", False)
        if k == "iff":
            acar, abytes, _ = check_expr(
                expr["a"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            bcar, bbytes, _ = check_expr(
                expr["b"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if acar != "Bool" or bcar != "Bool":
                raise SconError("'<=>' requires Bool operands")
            return ("Bool", f"(eq {abytes} {bbytes})", False)
        if k == "cmp":
            op = expr["op"]
            acar, abytes, _ = check_expr(
                expr["a"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            bcar, bbytes, _ = check_expr(
                expr["b"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if op in ("==", "!="):
                if acar != bcar:
                    raise SconError(f"{op!r} requires matching carriers, got {acar} and {bcar}")
                if op == "==":
                    return ("Bool", f"(eq {abytes} {bbytes})", False)
                return ("Bool", f"(not (eq {abytes} {bbytes}))", False)
            if acar != "Int" or bcar != "Int":
                raise SconError(f"{op!r} requires Int operands, got {acar} and {bcar}")
            if op == "<":
                return ("Bool", f"(lt {abytes} {bbytes})", False)
            if op == "<=":
                return ("Bool", f"(le {abytes} {bbytes})", False)
            if op == ">":
                return ("Bool", f"(not (le {abytes} {bbytes}))", False)
            if op == ">=":
                return ("Bool", f"(not (lt {abytes} {bbytes}))", False)
        if k == "if":
            ccar, cbytes, _ = check_expr(
                expr["cond"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if ccar != "Bool":
                raise SconError(f"'if' condition must be Bool, got {ccar}")
            ycar, ybytes, _ = check_expr(
                expr["yes"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            ncar, nbytes, _ = check_expr(
                expr["no"], params, allow_current, allow_pre, allow_post, result_carrier
            )
            if ycar != ncar:
                raise SconError(f"'if' branches must match carriers, got {ycar} and {ncar}")
            return (ycar, f"(if {cbytes} {ybytes} {nbytes})", False)
        raise SconError(f"unsupported expression node {k!r}")

    # Elaborate state initializers
    state_ir_list = []
    for sname in sorted(states):
        sdecl = states[sname]
        car, expr_bytes, _ = check_expr(sdecl["expr"], {})
        if car != state_carriers[sname]:
            raise SconError(f"state {sname!r} initializer expects {state_carriers[sname]}, got {car}")
        state_ir_list.append(f"(initial {sname} {state_dom_bytes[sname]} {expr_bytes})")

    # Elaborate rules
    rule_ir_list = []
    for rname in sorted(rules):
        rdecl = rules[rname]
        formals_info, ret_car, ret_bytes = rule_sigs[rname]
        param_map = {pn: pc for pn, pc, _ in formals_info}
        bcar, bbytes, _ = check_expr(rdecl["body"], param_map)
        if bcar != ret_car:
            raise SconError(f"rule {rname!r} body expects {ret_car}, got {bcar}")
        formals_parts = [f"(field {pn} {pb})" for pn, _, pb in formals_info]
        formals_str = (" " + " ".join(formals_parts)) if formals_parts else ""
        rule_ir_list.append(f"(rule {rname} (formals{formals_str}) {ret_bytes} {bbytes})")

    # Elaborate system invariants and steps
    inv_ir_list = []
    for label in sorted(invariants):
        car, ebytes, _ = check_expr(invariants[label]["expr"], {}, allow_current=True)
        if car != "Bool":
            raise SconError(f"invariant {label!r} must be Bool")
        inv_ir_list.append(f"(claim {label} {ebytes})")

    step_ir_list = []
    for label in sorted(steps):
        car, ebytes, _ = check_expr(steps[label]["expr"], {}, allow_pre=True, allow_post=True)
        if car != "Bool":
            raise SconError(f"step invariant {label!r} must be Bool")
        step_ir_list.append(f"(claim {label} {ebytes})")

    # Elaborate features
    feature_ir_list = []
    for fname in sorted(features):
        fdecl = features[fname]
        is_rel = fdecl["relation"]

        # Inputs
        input_carriers: dict[str, str] = {}
        input_dom_bytes: dict[str, str] = {}
        for pname, pdom in fdecl["inputs"]:
            if pname in sys_names:
                raise SconError(f"feature parameter {pname!r} shadows system declaration")
            if pname in input_carriers:
                raise SconError(f"duplicate parameter {pname!r} in feature {fname!r}")
            pcar, pbytes = check_domain(pdom)
            input_carriers[pname] = pcar
            input_dom_bytes[pname] = pbytes

        # Result type
        if fdecl["result_type"]["kind"] == "unit":
            res_car = None
            res_dom_bytes = "(unit)"
            if not states:
                raise SconError(f"stateless feature {fname!r} must declare a result type")
        else:
            res_car, res_dom_bytes = check_domain(fdecl["result_type"])

        assumes: dict[str, str] = {}
        requires: dict[str, str] = {}
        ensures: dict[str, str] = {}
        clause_labels: set[str] = set()
        next_eqs: dict[str, str] = {}
        changes_set: set[str] = set()
        unchanged_set: set[str] = set()
        result_expr_bytes: str | None = None

        for item in fdecl["items"]:
            ik = item["kind"]
            if ik in ("assume", "requires", "ensures"):
                label = item["label"]
                if label in clause_labels:
                    raise SconError(f"duplicate clause label {label!r} in feature {fname!r}")
                clause_labels.add(label)
                if ik in ("assume", "requires"):
                    car, ebytes, _ = check_expr(item["expr"], input_carriers, allow_pre=True)
                else:
                    car, ebytes, _ = check_expr(
                        item["expr"], input_carriers, allow_pre=True, allow_post=True,
                        result_carrier=res_car,
                    )
                if car != "Bool":
                    raise SconError(f"{ik} {label!r} in feature {fname!r} must be Bool")
                {"assume": assumes, "requires": requires, "ensures": ensures}[ik][label] = ebytes
            elif ik == "next":
                if is_rel:
                    raise SconError(f"relation feature {fname!r} cannot contain 'next' equation")
                sfield = item["name"]
                if sfield not in state_carriers:
                    raise SconError(f"unknown state field {sfield!r} in 'next'")
                if sfield in next_eqs or sfield in unchanged_set:
                    raise SconError(f"duplicate frame coverage for field {sfield!r} in feature {fname!r}")
                car, ebytes, _ = check_expr(item["expr"], input_carriers, allow_pre=True)
                if car != state_carriers[sfield]:
                    raise SconError(f"next {sfield!r} expects {state_carriers[sfield]}, got {car}")
                next_eqs[sfield] = ebytes
                changes_set.add(sfield)
            elif ik == "result":
                if is_rel:
                    raise SconError(f"relation feature {fname!r} cannot contain 'result' equation")
                if res_car is None:
                    raise SconError(f"feature {fname!r} has no result type")
                if result_expr_bytes is not None:
                    raise SconError(f"duplicate result equation in feature {fname!r}")
                car, ebytes, _ = check_expr(item["expr"], input_carriers, allow_pre=True)
                if car != res_car:
                    raise SconError(f"result equation expects {res_car}, got {car}")
                result_expr_bytes = ebytes
            elif ik == "changes":
                if not is_rel:
                    raise SconError(f"model feature {fname!r} cannot contain 'changes'")
                for sfield in item["names"]:
                    if sfield not in state_carriers:
                        raise SconError(f"unknown state field {sfield!r} in 'changes'")
                    if sfield in changes_set or sfield in unchanged_set:
                        raise SconError(f"duplicate frame coverage for field {sfield!r} in feature {fname!r}")
                    changes_set.add(sfield)
            elif ik == "unchanged":
                for sfield in item["names"]:
                    if sfield not in state_carriers:
                        raise SconError(f"unknown state field {sfield!r} in 'unchanged'")
                    if sfield in changes_set or sfield in unchanged_set:
                        raise SconError(f"duplicate frame coverage for field {sfield!r} in feature {fname!r}")
                    unchanged_set.add(sfield)

        # Complete frame check
        covered = changes_set | unchanged_set
        if covered != set(state_carriers):
            missing = sorted(set(state_carriers) - covered)
            raise SconError(f"incomplete frame in feature {fname!r}: missing {missing}")

        if is_rel:
            if not ensures:
                raise SconError(f"relation feature {fname!r} requires at least one 'ensures' clause")
            body_ir = "(relation)"
        else:
            if res_car is not None and result_expr_bytes is None:
                raise SconError(f"model feature {fname!r} missing required 'result' equation")
            next_parts = [f"(next {sf} {next_eqs[sf]})" for sf in sorted(next_eqs)]
            next_group = "(next_fields" + ((" " + " ".join(next_parts)) if next_parts else "") + ")"
            out_ir = result_expr_bytes if result_expr_bytes is not None else "(unit)"
            body_ir = f"(model {next_group} {out_ir})"

        def fmt_group(tag: str, items_list: list[str]) -> str:
            return f"({tag}" + ((" " + " ".join(items_list)) if items_list else "") + ")"

        inputs_ir = fmt_group(
            "inputs",
            [f"(field {pn} {input_dom_bytes[pn]})" for pn in sorted(input_carriers)],
        )
        assumes_ir = fmt_group(
            "assumptions", [f"(claim {lb} {assumes[lb]})" for lb in sorted(assumes)]
        )
        requires_ir = fmt_group(
            "requirements", [f"(claim {lb} {requires[lb]})" for lb in sorted(requires)]
        )
        changes_ir = fmt_group("changes", sorted(changes_set))
        unchanged_ir = fmt_group("unchanged", sorted(unchanged_set))
        frame_ir = f"(frame {changes_ir} {unchanged_ir})"
        posts_ir = fmt_group(
            "postconditions", [f"(claim {lb} {ensures[lb]})" for lb in sorted(ensures)]
        )
        feature_ir_list.append(
            f"(feature {fname} {inputs_ir} {res_dom_bytes} {assumes_ir} "
            f"{requires_ir} {frame_ir} {body_ir} {posts_ir})"
        )

    def fmt_top(tag: str, items_list: list[str]) -> str:
        return f"({tag}" + ((" " + " ".join(items_list)) if items_list else "") + ")"

    types_sorted = [
        enum_ir[t] if t in enum_ir else record_ir[t]
        for t in sorted(set(enum_ir) | set(record_ir))
    ]
    return (
        f"(system {version} {sys_name} "
        f"{fmt_top('types', types_sorted)} "
        f"{fmt_top('state', state_ir_list)} "
        f"{fmt_top('rules', rule_ir_list)} "
        f"{fmt_top('invariants', inv_ir_list)} "
        f"{fmt_top('steps', step_ir_list)} "
        f"{fmt_top('features', feature_ir_list)})"
    )


def digest_bytes(domain_tag: str, node_bytes: str) -> str:
    payload = domain_tag.encode("ascii") + b"\x00" + node_bytes.encode("ascii")
    return hashlib.sha256(payload).hexdigest()


def elaborate_expr(expr_text: str, env_header: str = "", reader=elaborate_unit) -> str:
    """Parse and elaborate a standalone expression inside a synthetic wrapper."""
    wrapper = (
        "scon 0.1\n"
        "system ExprWrap {\n"
        f"{env_header}"
        "  feature f(a: Int[0..10], b: Int[0..10], x: Int[0..10], p: Bool, q: Bool, n: Int[1..10]) -> Bool {\n"
        f"    result = ({expr_text}) == ({expr_text})\n"
        "  }\n"
        "}\n"
    )
    ir = reader(wrapper.encode("utf-8"))
    # Extract the first operand of (eq <expr> <expr>) inside (model (next_fields) (eq ...))
    marker = "(model (next_fields) (eq "
    start = ir.index(marker) + len(marker)
    depth = 0
    for idx in range(start, len(ir)):
        if ir[idx] == "(":
            depth += 1
        elif ir[idx] == ")":
            depth -= 1
            if depth == 0:
                return ir[start : idx + 1]
    raise AssertionError("failed to extract expression IR")


COUNTER_SCON = """\
scon 0.1
system Counter {
  state n: Int[0..2] = 0

  feature inc() {
    requires room: pre.n < 2
    next n = pre.n + 1
    ensures grows: pre.n < post.n
  }
}
"""

ROUTER_SCON = """\
scon 0.1
system Router {
  enum Route { East, West }
  relation feature choose(westReady: Bool) -> Route {
    ensures available: result == Route.West => westReady
  }
}
"""

ENTRY_SCON = """\
scon 0.1
system Entry {
  enum Mode {
    Closed,
    Open,
    Locked
  }
  record Event {
    now: Int[0..99],
    unlock: Bool
  }
  state mode: Mode = Mode.Locked
  state last: Int[0..99] = 0
  step ordered: pre.last <= post.last
  feature tick(e: Event) {
    assume sample: pre.last <= e.now
    next last = e.now
    next mode = if e.unlock then Mode.Closed else pre.mode
    ensures locked: (post.mode == Mode.Locked) <=> (pre.mode == Mode.Locked and not e.unlock)
  }
  feature enter() {
    requires ready: pre.mode == Mode.Closed
    next mode = Mode.Open
    unchanged last
    ensures entered: post.mode == Mode.Open
  }
}
"""

SCHEDULER_SCON = """\
scon 0.1
system Scheduler {
  state pending: Int[0..10] = 4
  state active: Bool = true
  step draining: post.pending <= pre.pending
  relation feature grant() -> Int[1..10] {
    requires work: pre.active and pre.pending > 0
    changes pending
    unchanged active
    ensures accounted: post.pending + result == pre.pending
  }
}
"""

PRICE_SCON = """\
scon 0.1
system Price {
  feature quote(cents: Int[0..1000000]) -> Int[0..1000000] {
    result = if cents < 10000 then cents else cents - div_floor(10 * cents, 100)
    ensures policy: result == (if cents < 10000 then cents else div_floor(9 * cents + 9, 10))
  }
}
"""


def main(reader=elaborate_unit):
    if "json" in sys.modules:
        raise AssertionError("Phase 2 verifier must not import json")

    # 1. Expression-only controls (including the 6 original CORE_IR.md digests)
    expr_env = (
        "  enum Route { East, West }\n"
        "  record Order { lots: Int[1..10], live: Bool }\n"
    )
    expr_controls = [
        ("-3", "(int -3)", "7eb93a8f4174fb3300a90d2a2d45c0f2f108e48a291d39e2365825c42e88d916"),
        ("x * 2", "(mul_const 2 (param x))", "20a964d3972bd8628e8d3ce8ac0fbd246acdf445d6f1d091bc8b21c51e65c401"),
        ("2 * x", "(mul_const 2 (param x))", "20a964d3972bd8628e8d3ce8ac0fbd246acdf445d6f1d091bc8b21c51e65c401"),
        ("a - b", "(sub (param a) (param b))", "2b06e8a851af4c812bf86e1efcbf835d061282926c511dd5becd5b9c77d40fe3"),
        ("b - a", "(sub (param b) (param a))", "3387cf73f0dda44261741a8c17bb1ac3aaf053a3b796c643e17e4fdb6db554cc"),
        ("Route.East", "(enum_value Route East)", "e037c08ae9a054b17c555080cf1d88f93a76301dfbf3149a90dc02f1811fc3ea"),
        ("false", "(bool false)", "11a76753b42f1d7bff03d09f8ebe7a0283d7587a339f6ce6e301b33725397e15"),
        # Phase 2 extended desugaring & normalization controls
        ("a != b", "(not (eq (param a) (param b)))", "45d3cea2b13b88d699a51010a2a98807941b762ea5c4e9c1c70dbbb8f080fc66"),
        ("a > b", "(not (le (param a) (param b)))", "856e3d416d558e509d946efef9f2cc541951253cef29332bb20e5acdf8c7f0e5"),
        ("a >= b", "(not (lt (param a) (param b)))", "d99b6f091af632ba316dcf7cf33091ffb1a6267110d228a989ccf9b8454316d7"),
        ("p => q", "(if (param p) (param q) (bool true))", "0ca10ab01ff373b21051b85867b97d55277ef8a13cc34476f5fede299bf045e1"),
        ("p <=> q", "(eq (param p) (param q))", "aa77c0c1ef95235f5e95805d74f34dfe283281cc080290b4c0397b8d67cc9193"),
        ("2 * 3", "(mul_const 2 (int 3))", "93fcfbfb6139bc13f7031eedf47adcf69a81278e733261f45df713733b21bfe6"),
        ("div_floor(a, 100)", "(div_floor (param a) 100)", "cf5dbb0c08df3c55752b9172e82c18da4021d370de8b67136ff8d3a39dcb8d57"),
        ("Order { lots = n, live = true }", "(construct Order (entries (entry live (bool true)) (entry lots (param n))))", "6431eaae3d8e7765f45dc7ccfbfca936ede8bf39674005523e7ebbbad8ac8e43"),
        ("Order {\n  live = true,\n  lots = n\n}", "(construct Order (entries (entry live (bool true)) (entry lots (param n))))", "6431eaae3d8e7765f45dc7ccfbfca936ede8bf39674005523e7ebbbad8ac8e43"),
        ("a - -3", "(sub (param a) (int -3))", "e5d6da3960a66ed8f4fef5d48585870b279eaca5c2df0611120268fe58898d26"),
        ("a -1", "(sub (param a) (int 1))", "b91f53843fbd8fa47234faf59771da89ac0f4ba389c0f92d329c1d589edf3ae3"),
    ]
    for src, expected_ir, expected_hash in expr_controls:
        got_ir = elaborate_expr(src, expr_env, reader)
        if got_ir != expected_ir:
            raise AssertionError(f"expr {src!r}: got {got_ir!r}, expected {expected_ir!r}")
        got_hash = digest_bytes("scon/core-expr/0.1", got_ir)
        if got_hash != expected_hash:
            raise AssertionError(f"expr digest {src!r}: got {got_hash}, expected {expected_hash}")
        if "--print" in sys.argv:
            print(f"EXPR | {src!r} | {got_ir} | {got_hash}")

    # 2. Full-system canonical IR vectors (domain: scon/core/0.1)
    systems = [
        ("Counter", COUNTER_SCON, "ffc64a4011caac56a1d7b50aa27b3addc6a5356af0f9769ab4072a726e416b45"),
        ("Router", ROUTER_SCON, "9024d89579035d6d655ee3796fa75a51e60be2dca5684f0b0e92f61d79a161de"),
        ("Entry", ENTRY_SCON, "fda6eeb71ec25c40aed6161f55f8c3d19b60ea24d6c758efd5d20bf8fafe93d7"),
        ("Scheduler", SCHEDULER_SCON, "d9853193e54d26a6fb3077d277af763d0ed4655d3fd2708939f21acff6f5d488"),
        ("Price", PRICE_SCON, "9267d4b57d727c0654d67ae7888eb2692db503b6d17ecb41a95f0ce927bb244f"),
    ]
    system_digests = {}
    for name, src, expected_hash in systems:
        ir = reader(src.encode("utf-8"))
        h = digest_bytes("scon/core/0.1", ir)
        if h != expected_hash:
            raise AssertionError(f"system digest {name!r}: got {h}, expected {expected_hash}")
        system_digests[name] = (ir, h)
        if "--print" in sys.argv:
            print(f"SYS  | {name} | {h}\n     | {ir}")

    # 3. Canonical invariance checks (formatting, comments, CRLF, declaration order)
    counter_reformatted = (
        "// header comment\r\n"
        "scon 0.1\r\n"
        "system Counter {\r\n"
        "  feature inc() {\r\n"
        "    ensures grows: (pre.n < post.n)\r\n"
        "    next n = (pre.n + 1)\r\n"
        "    requires room: pre.n < 2\r\n"
        "  }\r\n"
        "  state n: Int[0..2] = 0 // inline comment\r\n"
        "}\r\n"
    )
    if reader(counter_reformatted.encode("utf-8")) != system_digests["Counter"][0]:
        raise AssertionError("reformatted Counter produced a different Core IR")

    entry_singleline = ENTRY_SCON.replace(
        "enum Mode {\n    Closed,\n    Open,\n    Locked\n  }",
        "enum Mode { Locked, Open, Closed }",
    ).replace(
        "record Event {\n    now: Int[0..99],\n    unlock: Bool\n  }",
        "record Event { unlock: Bool, now: Int[0..99] }",
    )
    if reader(entry_singleline.encode("utf-8")) != system_digests["Entry"][0]:
        raise AssertionError("single-line reordered Entry produced a different Core IR")

    # 4. Canonical sensitivity checks (semantic/label/frame differences MUST change hash)
    entry_explicit_copy = ENTRY_SCON.replace("unchanged last", "next last = pre.last")
    if reader(entry_explicit_copy.encode("utf-8")) == system_digests["Entry"][0]:
        raise AssertionError("unchanged vs explicit copy equation must produce different Core IR")

    counter_relabeled = COUNTER_SCON.replace("ensures grows:", "ensures increases:")
    if reader(counter_relabeled.encode("utf-8")) == system_digests["Counter"][0]:
        raise AssertionError("renamed clause label must produce different Core IR")

    router_extra_case = ROUTER_SCON.replace("East, West", "East, West, North")
    if reader(router_extra_case.encode("utf-8")) == system_digests["Router"][0]:
        raise AssertionError("altered enum membership must produce different Core IR")

    # 5. Rejection cases from SIP 0003
    reject_cases = [
        ("multiline_frame", b"scon 0.1\nsystem Z { state a:Bool = true\nstate b:Bool = true\nfeature f() { unchanged a,\n b } }"),
        ("inverted_negative_interval", b"scon 0.1\nsystem Z { feature f(x:Int[-2..-100]) -> Bool { result = true } }"),
        ("unsupported_version", COUNTER_SCON.replace("scon 0.1", "scon 0.2").encode("utf-8")),
        ("legacy_json", b'{"specification": "scon/draft-1"}'),
        ("empty_file", b""),
        ("utf8_bom", b"\xef\xbb\xbf" + COUNTER_SCON.encode("utf-8")),
        ("lone_cr", COUNTER_SCON.replace("\n", "\r").encode("utf-8")),
        ("moved_clause", "scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    requires room: pre.n < 2\n    next n = pre.n + 1\n  }\n  ensures grows: pre.n < post.n\n}\n".encode("utf-8")),
        ("missing_frame", "scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    requires room: pre.n < 2\n    ensures grows: pre.n < post.n\n  }\n}\n".encode("utf-8")),
        ("duplicate_frame", "scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    next n = pre.n + 1\n    unchanged n\n    ensures grows: pre.n < post.n\n  }\n}\n".encode("utf-8")),
        ("model_missing_result", "scon 0.1\nsystem Router {\n  enum Route { East, West }\n  feature choose(westReady: Bool) -> Route {\n    ensures available: result == Route.West => westReady\n  }\n}\n".encode("utf-8")),
        ("post_in_requires", "scon 0.1\nsystem Counter {\n  state n: Int[0..2] = 0\n  feature inc() {\n    requires room: post.n < 2\n    next n = pre.n + 1\n  }\n}\n".encode("utf-8")),
        ("negative_zero", "scon 0.1\nsystem Z {\n  feature f() -> Int[0..1] {\n    result = -0\n  }\n}\n".encode("utf-8")),
        ("leading_zero", "scon 0.1\nsystem Z {\n  feature f() -> Int[0..1] {\n    result = 01\n  }\n}\n".encode("utf-8")),
        ("unary_minus", "scon 0.1\nsystem Z {\n  feature f(x: Int[0..1]) -> Int[-1..1] {\n    result = -x\n  }\n}\n".encode("utf-8")),
        ("chained_cmp", "scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Bool {\n    result = 0 < x < 2\n  }\n}\n".encode("utf-8")),
        ("chained_mul", "scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Int[0..12] {\n    result = 2 * 3 * x\n  }\n}\n".encode("utf-8")),
        ("nested_mul", "scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Int[0..12] {\n    result = 2 * (3 * x)\n  }\n}\n".encode("utf-8")),
        ("var_var_mul", "scon 0.1\nsystem Z {\n  feature f(x: Int[0..2], y: Int[0..2]) -> Int[0..4] {\n    result = x * y\n  }\n}\n".encode("utf-8")),
        ("div_floor_zero", "scon 0.1\nsystem Z {\n  feature f(x: Int[0..2]) -> Int[0..2] {\n    result = div_floor(x, 0)\n  }\n}\n".encode("utf-8")),
        ("reserved_field_name", "scon 0.1\nsystem Z {\n  state step: Int[0..1] = 0\n  feature f() {\n    unchanged step\n  }\n}\n".encode("utf-8")),
        ("dup_record_entry", "scon 0.1\nsystem Z {\n  record R { a: Bool }\n  feature f() -> R {\n    result = R { a = true, a = false }\n  }\n}\n".encode("utf-8")),
        ("rule_cycle", "scon 0.1\nsystem Z {\n  rule r1(x: Int) -> Int = if false then r2(x) else 0\n  rule r2(x: Int) -> Int = if false then r1(x) else 0\n  feature f(x: Int[0..1]) -> Int[0..1] {\n    result = r1(x)\n  }\n}\n".encode("utf-8")),
        ("relation_no_ensures", "scon 0.1\nsystem Z {\n  relation feature f() -> Bool {\n    requires ok: true\n  }\n}\n".encode("utf-8")),
    ]
    for cname, payload in reject_cases:
        try:
            reader(payload)
        except SconError:
            continue
        raise AssertionError(f"negative control {cname!r} was unexpectedly accepted")

    # Off-by-one limits, exact decimals and source/frame grammar boundaries.
    huge = "1" * 4301
    reader(PRICE_SCON.replace("1000000", huge).replace(", 100)", f", {huge})").encode())
    reader(b"scon 0.1\nsystem Z { feature f(x:Int[-100..-2]) -> Bool { result = true } }")
    reader(b"scon 0.1\nsystem Z { feature f() -> Bool { result = " + b"not " * 127 + b"true } }")
    chain = ["rule r0() -> Bool = true"]
    for i in range(1, 19):
        chain.append(f"rule r{i}() -> Bool = r{i-1}() and r{i-1}()")
    for source in (
        "scon 0.1\nsystem Z { feature f() -> Bool { result = " + "not " * 1100 + "true } }",
        "scon 0.1\nsystem Z { feature f() -> Bool { result = " + "not " * 128 + "true } }",
        "scon 0.1\nsystem Z {\n" + "\n".join(chain) + "\nfeature f() -> Bool { result = r18() } }",
    ):
        try:
            reader(source.encode())
        except ResourceLimit:
            continue
        raise AssertionError("work budget was not enforced")
    print(
        f"SIP 0003 / Core IR: {len(expr_controls)} expression controls, "
        f"{len(systems)} full-system hashes, 5 canonical invariance/sensitivity checks "
        f"and {len(reject_cases)} rejection controls passed (zero JSON dependencies)"
    )


if __name__ == "__main__":
    main()
