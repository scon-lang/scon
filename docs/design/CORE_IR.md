# Core IR for SCON 0.1 native source

**Accepted alongside [SIP 0003](../../proposals/0003-native-source.md) (Phase 2).** A native reader builds this typed representation in memory. The canonical byte format below defines `contract_ir_hash` and enables cross-reader comparison. Authors never have to write, store or load an IR file.

## Node dictionary

A node has a fixed ASCII tag and the children listed in order. A repeated group with no children is still present. This dictionary covers source declarations, expressions and features. Evidence records and transport messages have separate identities.

| Group | Tag and children |
| --- | --- |
| System | `system(version, name, types, state, rules, invariants, steps, features)` |
| Type declaration | `enum(name, cases)` or `record(name, fields)` |
| Field | `field(name, domain)`. State uses `initial(name, domain, expression)`. |
| Domain / carrier | `boolean()`, `interval(lo, hi)`, `named(name)`, `integer()` (rule signatures only), `unit()` (absent feature result or Unit model output) |
| Rule | `rule(name, formals, carrier, body)` with positional `field` children in `formals` |
| Feature | `feature(name, inputs, result_type, assumptions, requirements, frame, body, postconditions)` |
| Frame | `frame(changes, unchanged)`. In a model, `changes` lists fields with `next` equations and `unchanged` lists framed fields. In a relation, `changes` lists fields permitted to change. |
| Body | `model(next_fields, output)` or `relation()`. Each next field is `next(name, expression)`. |
| Claim | `claim(label, expression)`. Its containing group identifies its phase. |
| Literal | `int(value)`, `bool(value)` or `enum_value(type_name, case_name)` |
| Reference | `param(name)`, `current(name)`, `pre(name)`, `post(name)` or `result()`. `current` is for a one-state invariant. |
| Record | `construct(type_name, entries)` with `entry(name, expression)` children sorted by ascending ASCII field name, or `project(expression, name)` |
| Local call | `call(rule_name, arguments)` with positional expressions |
| Exact arithmetic | `add(a,b)`, `sub(a,b)`, `mul_const(k,a)` or `div_floor(a,d)` |
| Predicate and choice | `eq(a,b)`, `lt(a,b)`, `le(a,b)`, `not(p)`, `and(p,q)`, `or(p,q)` or `if(p,a,b)` |

For each name resolve its binding in the enclosing system, rule or feature. Store the expression's carrier in memory. The digest projection omits derived carrier caches, pointers, source locations and presentation. The declarations and type rules uniquely reconstruct every carrier. Type errors, missing declarations, invalid scopes, cycles and frame errors prevent creation of a valid Core object.

## Canonical byte grammar

Use a single preorder traversal over a validated tree. Write `(`, the ASCII tag, one ASCII space before each child, and `)`. There are no quotes, trailing spaces, BOM or line endings. These delimiters are unambiguous because every atom is an ASCII identifier, the version `0.1`, `true`, `false`, or a canonical signed decimal integer. A zero-child node such as `(unit)` or `(types)` differs from an absent value. Any future introduction of arbitrary string literals requires a separate encoding decision.

```text
system      = "(system " version " " name
              " (types" { " " type_decl } ")"
              " (state" { " " initial } ")"
              " (rules" { " " rule } ")"
              " (invariants" { " " claim } ")"
              " (steps" { " " claim } ")"
              " (features" { " " feature } "))"

type_decl   = "(enum " name " (cases" { " " name } "))"
            | "(record " name " (fields" { " " field } "))"
field       = "(field " name " " type_ref ")"
initial     = "(initial " name " " domain " " expr ")"
domain      = "(boolean)" | "(interval " int_atom " " int_atom ")" | "(named " name ")"
type_ref    = domain | "(integer)"
result_type = domain | "(unit)"

rule        = "(rule " name " (formals" { " " field } ") " carrier " " expr ")"
carrier     = "(boolean)" | "(integer)" | "(named " name ")"
claim       = "(claim " name " " expr ")"

feature     = "(feature " name
              " (inputs" { " " field } ") " result_type
              " (assumptions" { " " claim } ")"
              " (requirements" { " " claim } ") " frame " " body
              " (postconditions" { " " claim } "))"
frame       = "(frame (changes" { " " name } ") (unchanged" { " " name } "))"
body        = "(model (next_fields" { " " next_eq } ") " output ")"
            | "(relation)"
next_eq     = "(next " name " " expr ")"
output      = expr | "(unit)"

expr        = "(int " int_atom ")" | "(bool " ("true" | "false") ")"
            | "(enum_value " name " " name ")"
            | "(param " name ")" | "(current " name ")"
            | "(pre " name ")" | "(post " name ")" | "(result)"
            | "(construct " name " (entries" { " " entry } "))"
            | "(project " expr " " name ")"
            | "(call " name " (arguments" { " " expr } "))"
            | "(add " expr " " expr ")" | "(sub " expr " " expr ")"
            | "(mul_const " int_atom " " expr ")"
            | "(div_floor " expr " " pos_int_atom ")"
            | "(eq " expr " " expr ")" | "(lt " expr " " expr ")" | "(le " expr " " expr ")"
            | "(not " expr ")" | "(and " expr " " expr ")" | "(or " expr " " expr ")"
            | "(if " expr " " expr " " expr ")"
entry       = "(entry " name " " expr ")"
```

### Ordering and normalization rules

- **Sorted groups (ascending ASCII by name or label):** `types`, `cases`, `fields`, `state`, `rules`, `invariants`, `steps`, `features`, `inputs`, `assumptions`, `requirements`, `changes`, `unchanged`, `next_fields`, `postconditions`, and record `entries`.
- **Positional groups (source order preserved):** rule `formals`, call `arguments`, and expression children.
- **Raw scalar atoms (not wrapped in `(int ...)`):** `lo` and `hi` in `interval`, `k` in `mul_const`, and `d` in `div_floor`. For two literals `k1 * k2`, keep `k1` as the raw atom and `k2` as `(int k2)`, e.g. `2 * 3` becomes `(mul_const 2 (int 3))`.
- **Surface desugaring:** Apply the [SIP 0003 desugaring table](../../proposals/0003-native-source.md#surface-desugaring-into-core-ir) before serialization (`!=`, `>`, `>=`, `=>`, `<=>`, `mul_const`).
- **Frame preservation:** In a model, `unchanged f` appears in `(unchanged ...)` and is omitted from `(next_fields ...)`. A hand-written `next f = pre.f` appears in `(changes ...)` and `(next_fields ...)`, preserving the distinction between an observed frame obligation and an identity equation.
- **Rejection before normalization:** Reject `-0`, `01`, `-x`, `div_floor(x, 0)`, `a * b` for two variables, `2 * 3 * x`, `2 * (3 * x)`, or duplicate record fields before constructing a Core tree.

## Domain separation and verified digests

Compute SHA-256 over `ASCII(domain_tag) || 0x00 || ASCII(node_bytes)` and encode as lowercase hex.
- Expression-only test controls use domain tag `scon/core-expr/0.1`. No expression digest authenticates a contract.
- Complete systems use domain tag `scon/core/0.1` to produce `contract_ir_hash`.

All digests below are verified directly from native source by the zero-JSON Phase 2 suite in [conformance/core_ir/check.py](../../conformance/core_ir/check.py).

### Expression controls (`scon/core-expr/0.1`)

| Source expression | Node bytes | Expected lowercase digest |
| --- | --- | --- |
| `-3` | `(int -3)` | `7eb93a8f4174fb3300a90d2a2d45c0f2f108e48a291d39e2365825c42e88d916` |
| `x * 2` or `2 * x` | `(mul_const 2 (param x))` | `20a964d3972bd8628e8d3ce8ac0fbd246acdf445d6f1d091bc8b21c51e65c401` |
| `a - b` | `(sub (param a) (param b))` | `2b06e8a851af4c812bf86e1efcbf835d061282926c511dd5becd5b9c77d40fe3` |
| `b - a` | `(sub (param b) (param a))` | `3387cf73f0dda44261741a8c17bb1ac3aaf053a3b796c643e17e4fdb6db554cc` |
| `Route.East` | `(enum_value Route East)` | `e037c08ae9a054b17c555080cf1d88f93a76301dfbf3149a90dc02f1811fc3ea` |
| `false` | `(bool false)` | `11a76753b42f1d7bff03d09f8ebe7a0283d7587a339f6ce6e301b33725397e15` |
| `a != b` | `(not (eq (param a) (param b)))` | `45d3cea2b13b88d699a51010a2a98807941b762ea5c4e9c1c70dbbb8f080fc66` |
| `a > b` | `(not (le (param a) (param b)))` | `856e3d416d558e509d946efef9f2cc541951253cef29332bb20e5acdf8c7f0e5` |
| `a >= b` | `(not (lt (param a) (param b)))` | `d99b6f091af632ba316dcf7cf33091ffb1a6267110d228a989ccf9b8454316d7` |
| `p => q` | `(if (param p) (param q) (bool true))` | `0ca10ab01ff373b21051b85867b97d55277ef8a13cc34476f5fede299bf045e1` |
| `p <=> q` | `(eq (param p) (param q))` | `aa77c0c1ef95235f5e95805d74f34dfe283281cc080290b4c0397b8d67cc9193` |
| `2 * 3` | `(mul_const 2 (int 3))` | `93fcfbfb6139bc13f7031eedf47adcf69a81278e733261f45df713733b21bfe6` |
| `div_floor(a, 100)` | `(div_floor (param a) 100)` | `cf5dbb0c08df3c55752b9172e82c18da4021d370de8b67136ff8d3a39dcb8d57` |
| `Order { lots = n, live = true }` or multiline reordered | `(construct Order (entries (entry live (bool true)) (entry lots (param n))))` | `6431eaae3d8e7765f45dc7ccfbfca936ede8bf39674005523e7ebbbad8ac8e43` |
| `a - -3` | `(sub (param a) (int -3))` | `e5d6da3960a66ed8f4fef5d48585870b279eaca5c2df0611120268fe58898d26` |
| `a -1` | `(sub (param a) (int 1))` | `b91f53843fbd8fa47234faf59771da89ac0f4ba389c0f92d329c1d589edf3ae3` |

### Full-system controls (`scon/core/0.1`)

| System | Coverage | Expected `contract_ir_hash` |
| --- | --- | --- |
| `Counter` | Stateful reference model, `Unit` result, `requires`, `next`, `ensures` | `ffc64a4011caac56a1d7b50aa27b3addc6a5356af0f9769ab4072a726e416b45` |
| `Router` | Stateless behavioral relation, `enum`, `=>`, `enum_value`, empty frame | `9024d89579035d6d655ee3796fa75a51e60be2dca5684f0b0e92f61d79a161de` |
| `Entry` | Multiline `enum` and `record`, `assume` with `pre.`, `step`, `unchanged`, `<=>`, projection | `fda6eeb71ec25c40aed6161f55f8c3d19b60ea24d6c758efd5d20bf8fafe93d7` |
| `Scheduler` | Stateful behavioral relation, `changes`, `unchanged`, `step`, `>` desugaring | `d9853193e54d26a6fb3077d277af763d0ed4655d3fd2708939f21acff6f5d488` |
| `Price` | Stateless model, `if/then/else`, `mul_const`, `div_floor` | `9267d4b57d727c0654d67ae7888eb2692db503b6d17ecb41a95f0ce927bb244f` |

Canonical bytes for `Counter` and `Router`:

```text
Counter:
(system 0.1 Counter (types) (state (initial n (interval 0 2) (int 0))) (rules) (invariants) (steps) (features (feature inc (inputs) (unit) (assumptions) (requirements (claim room (lt (pre n) (int 2)))) (frame (changes n) (unchanged)) (model (next_fields (next n (add (pre n) (int 1)))) (unit)) (postconditions (claim grows (lt (pre n) (post n)))))))

Router:
(system 0.1 Router (types (enum Route (cases East West))) (state) (rules) (invariants) (steps) (features (feature choose (inputs (field westReady (boolean))) (named Route) (assumptions) (requirements) (frame (changes) (unchanged)) (relation) (postconditions (claim available (if (eq (result) (enum_value Route West)) (param westReady) (bool true)))))))
```

## Phase 3 cross-reader requirement

The native Go frontend in Phase 3 must reproduce every expression digest, full-system `contract_ir_hash`, invariance property and rejection control in [conformance/core_ir/check.py](../../conformance/core_ir/check.py) with no JSON codec in its dependency graph.
