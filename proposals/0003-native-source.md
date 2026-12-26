# SIP 0003 · Native SCON source

**Status — Accepted for SCON 0.1 native source (Phase 2).** This document locks the Candidate A brace grammar, lexical rules, surface desugaring and zero-JSON build boundary for [SIP 0002](0002-language-foundation.md). It does not amend [Drafts 1–3](../SPECIFICATION.md). The [Phase 3 native reader](../internal/core/ir.go) implements this syntax.

## One file, one system

A native author needs a single UTF-8 `.scon` file. The source declares its language version. A reader resolves names and types in memory, then passes the resulting model directly to an evaluator or checker. There is no JSON grammar, schema, intermediate file, companion manifest or fallback reader in this path.

```text
scon 0.1
system Counter {
  state n: Int[0..2] = 0

  feature inc() {
    requires room: pre.n < 2
    next n = pre.n + 1
    ensures grows: pre.n < post.n
  }
}
```

Successive calls from the initial state produce 1 and 2 as the new values of n. The third request is excluded by `requires.room`. The state remains 2. The feature returns Unit on success. The state change is observable even without a result payload.

A stateless behavioral contract can express a choice without a reference algorithm.

```text
scon 0.1
system Router {
  enum Route { East, West }
  relation feature choose(westReady: Bool) -> Route {
    ensures available: result == Route.West => westReady
  }
}
```

When `westReady` is false, observing East conforms and observing West violates `ensures.available`. When it is true, either observation conforms. A request to execute this relation without an observation must not choose an arbitrary route.

## Lexical rules

- Reject a BOM, invalid UTF-8, NUL, lone carriage return and trailing documents. Accept LF and CRLF. Retain the original bytes for source identity. The first nonblank, noncomment line is the version header. Reject unknown versions explicitly.
- Spaces and tabs separate tokens. `//` begins a comment extending to the end of the line. Ignore blank lines. Outside parentheses, square brackets and comma-separated value or type braces (`enum { ... }`, `record { ... }` and `Type { ... }`), a newline separates declarations and feature items. Inside those delimiters, newlines and comments are ignored as whitespace. A closing brace can end the last item in a `system` or `feature` block. No implicit line continuation after an operator outside grouping delimiters.
- Names begin with an ASCII letter and continue with ASCII letters, digits or underscores. Case matters. Reserve the exact 30 keywords below; none may be used as a system, type, enum case, field, rule, feature, parameter or clause label name. Use longest matching operators (`<=>`, `=>`, `==`, `!=`, `<=`, `>=`, `..`, `->`, then single-character operators).
- Decimal integers have no prefix, separator, exponent or redundant leading zero. A negative integer has one adjacent minus followed by a nonzero digit and any remaining digits (`-[1-9][0-9]*`). Reject negative zero (`-0`) and leading zeros (`01`).
- Context-sensitive minus rule: `-` lexes as binary subtraction if and only if the immediately preceding non-comment token is an operand-ending token (`name`, `integer`, `true`, `false`, `result`, `)` or `}`). In every other position, `-` immediately followed by `[1-9]` lexes as a single negative `integer` token; `-0` or `-` not followed by a nonzero digit is a lexical error. There is no general unary minus.
- In the grammar, quoted words are literal tokens. Brackets mark an optional part, braces mark repetition and parentheses group alternatives. `lines` means zero or more newlines. `end` consumes one or more newlines or accepts the position immediately before the enclosing close brace. Each declaration consumes at least one token.

Reserved words (30, ascending ASCII order):

```text
Bool  Int  and  assume  changes  div_floor  else  ensures  enum  false
feature  if  invariant  next  not  or  post  pre  record  relation
requires  result  rule  scon  state  step  system  then  true  unchanged
```

## Grammar for SCON 0.1

```text
unit        = lines "scon" "0.1" newline lines "system" name "{"
              lines declaration { declaration } "}" lines EOF
declaration = (enum | record | state | rule | invariant | feature) end
enum        = "enum" name "{" lines names lines "}"
names       = name { lines "," lines name }
record      = "record" name "{" lines fields lines "}"
fields      = field { lines "," lines field }
field       = name ":" domain
domain      = "Bool" | "Int" "[" integer ".." integer "]" | name
carrier     = "Bool" | "Int" | name
state       = "state" field "=" expr
rule        = "rule" name "(" [formals] ")" "->" carrier "=" expr
formals     = formal { "," formal }
formal      = name ":" carrier
invariant   = ("invariant" | "step") name ":" expr
feature     = ["relation"] "feature" name "(" [fields] ")" ["->" domain]
              "{" lines item { item } "}"
item        = (predicate | equation | frame) end
predicate   = ("assume" | "requires" | "ensures") name ":" expr
equation    = "next" name "=" expr | "result" "=" expr
frame       = ("changes" | "unchanged") name { "," name }

expr        = "if" iff "then" iff "else" iff | iff
iff         = implication [ "<=>" implication ]
implication = disjunction [ "=>" implication ]
disjunction = conjunction { "or" conjunction }
conjunction = comparison { "and" comparison }
comparison  = sum [ ("==" | "!=" | "<" | "<=" | ">" | ">=") sum ]
sum         = product { ("+" | "-") product }
product     = unary [ "*" unary ]
unary       = "not" unary | projection
projection  = atom { "." name }
atom        = integer | "true" | "false" | "result"
            | ("pre" | "post") "." name
            | name [ "(" [arguments] ")" | "{" lines entries lines "}" ]
            | "div_floor" "(" expr "," integer ")"
            | "(" expr ")"
arguments   = expr { "," expr }
entries     = entry { lines "," lines entry }
entry       = name "=" expr
```

A new line must follow the version header. Keep each frame list on one line. The grouped `names` production applies only inside enum braces. A conditional used directly as another conditional’s condition or branch needs parentheses. Group repeated sums and Boolean operators from the left. Implication associates to the right. Comparisons, equivalence and literal multiplication cannot be chained. Validate both branches even when the guard is constant.

### Surface desugaring into Core IR

Surface operators that add no new semantic primitive lower deterministically before Core IR hashing while preserving left-to-right operand order:

| Surface form | Typing requirement | Core IR lowering |
| --- | --- | --- |
| `a != b` | `a, b` of the same carrier | `not(eq(a, b))` |
| `a > b` | `a, b : Int` | `not(le(a, b))` |
| `a >= b` | `a, b : Int` | `not(lt(a, b))` |
| `p => q` | `p, q : Bool` | `if(p, q, bool(true))` |
| `p <=> q` | `p, q : Bool` | `eq(p, q)` |
| `k * a` or `a * k` | One integer literal `k`, `a : Int` not directly a product | `mul_const(k, a)` |
| `k1 * k2` | Two integer literals | `mul_const(k1, int(k2))` |

## Static and dynamic obligations

The [in-memory Core dictionary](../docs/design/CORE_IR.md) defines the native translation target. The [preliminary comparison](../docs/design/SYNTAX_ALTERNATIVES.md) separates source-level observations from unmeasured authoring reliability.

The [type rules](../docs/design/TYPE_SYSTEM.md) refine the grammar. Named domains resolve to closed enums or flat records. A rule signature has only scalar carriers. Resolve type and rule declarations independently of source order and reject cycles. Resolve `Route.West` against the enum declaration and `e.now` against the carrier of e. Neither operation does a dynamic name lookup.

Check complete frames, result presence and phase visibility according to the [contract model](../docs/design/CONTRACT_MODEL.md). Retain the exact label and source span for each check. A diagnostic should identify the first offending token by one-based line and column, indicate the failed rule and show the owner when available. A diagnostic must not embed a machine-specific path in portable evidence.

Apply the [step semantics](../docs/design/FORMAL_SEMANTICS.md) to well-formed units. A successful static check does not establish safety. Never conflate an excluded request, false result, unsupported construct and incomplete check.

## Compatibility and rejected inputs

This is an intentional source break. The name `.scon` alone cannot determine the semantics of a contract. The native reader requires the header and has no automatic conversion path. Keep byte-stable draft examples and evidence associated with their historical revisions. The following outcomes are acceptance criteria for the native reader.

| Change to an example | Expected outcome |
| --- | --- |
| Replace the version with `0.2` | Unsupported version before evaluation |
| Supply a previous draft object or an empty file | Missing native header, no fallback |
| Change the indent of `ensures grows` within the same braces | Same owner and behavior |
| Move that clause past the feature's closing brace | Reject a feature predicate at system scope |
| Omit `next n` | Reject an incomplete frame |
| Add `unchanged n` alongside `next n` | Reject duplicate frame coverage |
| Change the relation to an ordinary feature with no result equation | Reject missing calculation |
| Make `requires room` depend on `post.n` | Reject an out-of-scope state reference |
| Drop `room` from Counter | Third increment is a range violation |
| Change `0..2` to `0..1` but retain the original guard | Second increment is a range violation |
| Replace an observation of `()` with missing data | Incomplete observation |
| Use `!=`, `>`, `>=` or multiline `enum`/`record` braces | Accepted; lowers to canonical Core IR without changing operand order |
| Use `-0`, `01`, `-pre.n`, `a < b < c` or `2 * 3 * x` | Reject at lexing or parsing |
| Use a reserved word (such as `step` or `result`) as a field or label name | Reject at lexing or parsing |

## Reader budgets

The Go and Python readers currently budget 4 MiB per source, 65,536 tokens excluding EOF, expression depth 128 and 100,000 visited expression nodes per unit. Count each expression root at depth one, parentheses as nodes, both conditional branches and each invoked rule body at each call site. A call with repeated references to its formal evaluates the argument once. These are implementation limits. Exceeding a budget or the host parser stack yields an unsupported workload, separate from a language error. Integer comparison remains exact even beyond Python's default decimal conversion limit.

## Native build acceptance

A clean build must be able to read, check and evaluate the examples with dependency downloads disabled. Inspect the transitive dependencies of the resulting command and its native packages, including any code used for diagnostics and verification. Fail this check on a JSON codec, schema library or a transport that pulls one in. Require the same tests to run without earlier draft readers, repository fixtures in another format, a network or a generated IR file.

The current toolchain couples draft decoding to several backends. A new implementation must demonstrate that the [native path](../docs/design/FRONTEND_MIGRATION.md) has no such dependency. Do not count a hidden converter or an external process that re-encodes the input as an independent reader.
