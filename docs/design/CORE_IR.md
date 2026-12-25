# Core IR for the native source review

**Proposed alongside [SIP 0003](../../proposals/0003-native-source.md).** A reader builds this typed representation in memory. The byte examples below are for comparing readers. Authors never have to write, store or load an IR file.

## Node dictionary

A node has a fixed tag and the children listed in order. A repeated group with no children is still present. This dictionary covers source expressions and features. Evidence records and transport messages have separate identities.

| Group | Tag and children |
| --- | --- |
| System | `system(version, name, types, state, rules, invariants, steps, features)` |
| Type declaration | `enum(name, cases)` or `record(name, fields)` |
| Field | `field(name, domain)`. State uses `initial(name, domain, expression)`. |
| Domain | `boolean()`, `interval(lo, hi)` or `named(name)`. A rule may use `integer()` for its integer carrier. |
| Rule | `rule(name, formals, carrier, body)` with positional `field` children in formals |
| Feature | `feature(name, inputs, result_type, assumptions, requirements, frame, body, postconditions)`. Use `unit()` for no result. |
| Frame | `frame(changes, unchanged)`. In a model, changes lists the fields with next equations. In a relation it lists the fields permitted to change. |
| Body | `model(next_fields, output)` or `relation()`. Each next field is `next(name, expression)`. A model with Unit result uses `unit()` as output. |
| Claim | `claim(label, expression)`. Its containing group identifies its phase. |
| Literal | `int(value)`, `bool(value)` or `enum_value(type_name, case_name)` |
| Reference | `param(name)`, `current(name)`, `pre(name)`, `post(name)` or `result()`. Current is for a one-state invariant. |
| Record | `construct(type_name, entries)` with `entry(name, expression)` children, or `project(expression, name)` |
| Local call | `call(rule_name, arguments)` with positional expressions |
| Exact arithmetic | `add(a,b)`, `sub(a,b)`, `mul_const(k,a)` or `div_floor(a,d)` |
| Predicate and choice | `eq(a,b)`, `lt(a,b)`, `le(a,b)`, `not(p)`, `and(p,q)`, `or(p,q)` or `if(p,a,b)` |

For each name resolve its binding in the enclosing system, rule or feature. Store the expression's carrier in memory. The digest projection omits derived carrier caches, pointers, source locations and presentation. The declarations and type rules must uniquely reconstruct every carrier. Type errors, missing declarations, invalid scopes, cycles and frame errors prevent creation of a valid Core object.

Represent each repeated group by its own tag from the table, for example `(arguments)` or `(unchanged a b)`. Sort named groups by ascending ASCII name or label. Keep formals and arguments positional, and keep expression children in semantic order. Feature inputs are named. Retain the difference between an observed frame obligation and an equation that happens to copy an old value. Record and enum identities include their declared names.

## Byte comparison experiment

Use a single traversal over a validated tree. Write an opening parenthesis, the ASCII tag, one ASCII space before each child and a closing parenthesis. These delimiters are unambiguous because the only atoms are identifiers, the provisional version `0.1`, Boolean literals and canonical signed decimal integers. A zero-child node such as `(unit)` differs from an absent value. No quotes, separators between nodes other than the specified spaces, byte order mark, trailing spaces or line endings. Any future introduction of arbitrary strings requires a separate encoding decision.

Apply the [normalization rules](EVIDENCE_AND_RECEIPTS.md) first. For example, `p => q` yields `(if (param p) (param q) (bool true))` when p and q are Boolean parameters. Reordering declarations may leave the tree unchanged. Changing a feature's mode, moving a label to another phase or changing an enum's membership must change the tree.

For the following **expression-only** controls compute SHA-256 over ASCII `scon/core-expr/0.1`, one zero byte and the exact node bytes. These values test framing and ordering independently of a native parser. Use a separate domain for complete systems. No expression digest authenticates a contract.

| Source expression | Node bytes | Expected lowercase digest |
| --- | --- | --- |
| `-3` | `(int -3)` | `7eb93a8f4174fb3300a90d2a2d45c0f2f108e48a291d39e2365825c42e88d916` |
| `x * 2` or `2 * x` | `(mul_const 2 (param x))` | `20a964d3972bd8628e8d3ce8ac0fbd246acdf445d6f1d091bc8b21c51e65c401` |
| `a - b` | `(sub (param a) (param b))` | `2b06e8a851af4c812bf86e1efcbf835d061282926c511dd5becd5b9c77d40fe3` |
| `b - a` | `(sub (param b) (param a))` | `3387cf73f0dda44261741a8c17bb1ac3aaf053a3b796c643e17e4fdb6db554cc` |
| `Route.East` | `(enum_value Route East)` | `e037c08ae9a054b17c555080cf1d88f93a76301dfbf3149a90dc02f1811fc3ea` |
| `false` | `(bool false)` | `11a76753b42f1d7bff03d09f8ebe7a0283d7587a339f6ce6e301b33725397e15` |

Reject a source containing `-0`, `01`, `div_floor(x,0)`, `a*b` for two variables or a duplicate record field before normalization. A tool cannot repair a malformed expression by simplifying it into a valid one.

## What remains to demonstrate

Compare independently elaborated systems, including the two examples in SIP 0003. Compare ordered checks, frame sets, bindings and observable outcomes as well as bytes. Two digest utilities agreeing on hand-supplied bytes establishes only the hashing step. It gives no evidence that two readers construct the same tree.
