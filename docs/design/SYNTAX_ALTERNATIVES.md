# Three native syntax candidates

**Illustrative, unapproved source fragments.** None is accepted by today's readers. The main block for each notation contains six independent system examples. The same [types](TYPE_SYSTEM.md), [contract model](CONTRACT_MODEL.md) and [evaluation order](FORMAL_SEMANTICS.md) apply throughout. Omit the undecided version envelope in all three. No notation changes a legacy file.

## The common experiment

| System | Promise and boundary to inspect |
| --- | --- |
| Counter | Two increments fit. The third fails `room`, keeping 2. |
| Transfer | Move indivisible tokens between two fixed accounts. At (10,0), moving 10 gives (0,10). A further 1 fails `funds`. Zero is out of domain. |
| Risk | A toy order gate accepts exactly when current plus order is at most 10 lots. At (8,2) return true, at (8,3) return false. No fills or price model. |
| Access | Allow only an authenticated owner. A non-owner gets a successful false decision. Caller-supplied facts have no authentication mechanism here. |
| Door | A two-state machine. Opening a closed door succeeds. Reopening fails `closed`. Closing an open door restores the initial state. |
| Robot | A discrete command gate. Given an asserted fresh sample, a blocked path forbids a move command. A stale sample fails `sample` and gives no decision. There is no guarantee of stopping, braking or sensor accuracy. |

Risk's `cap` only forbids excessive approvals. The result equation also specifies when to approve. A permanently false replacement satisfies `cap` alone. The distinction tests whether readers can separate the definition from the strength of one named guarantee. The same issue arises for Access. Robot deliberately illustrates the cost of an environmental premise. If a stale sample must force a false decision, remove that premise, include `fresh` in the result and assert denial on stale inputs.

## A · Explicit braces, one equation per line

Block delimiters identify the owner. A newline ends a declaration outside parentheses and brackets. In expression position braces following a record type construct a value, as in `Order { lots = n, live = true }`. `=` defines a value, `==` compares two values. `pre` and `post` name observations. There is no assignment statement.

```text
system Counter {
  state n: Int[0..2] = 0
  feature inc() {
    requires room: pre.n < 2
    next n = pre.n + 1
    ensures grows: pre.n < post.n
  }
}

system Transfer {
  state a: Int[0..10] = 10
  state b: Int[0..10] = 0
  invariant total: a + b == 10
  feature move(m: Int[1..10]) {
    requires funds: m <= pre.a
    next a = pre.a - m
    next b = pre.b + m
    ensures credit: post.b - pre.b == m
  }
}

system Risk {
  rule fits(x: Int, y: Int) -> Bool = x + y <= 10
  feature approve(held: Int[0..10], lots: Int[1..10]) -> Bool {
    result = fits(held, lots)
    ensures cap: result => held + lots <= 10
  }
}

system Access {
  feature read(auth: Bool, owner: Bool) -> Bool {
    result = auth and owner
    ensures private: result => (auth and owner)
  }
}

system Door {
  state open: Bool = false
  feature enter() {
    requires closed: not pre.open
    next open = true
    ensures opened: post.open
  }
  feature close() {
    requires opened: pre.open
    next open = false
    ensures closed: not post.open
  }
}

system Robot {
  feature move(fresh: Bool, clear: Bool, request: Bool) -> Bool {
    assume sample: fresh
    result = request and clear
    ensures interlock: result => clear
  }
}
```

Grammar sketch for A, omitting line separators and lexical details. Repetitions in the grammar do not relax uniqueness, phase or completeness checks.

```text
system   ::= "system" Name "{" (typeDecl | state | rule | invariant | step | feature)+ "}"
state    ::= "state" Name ":" domain "=" expr
typeDecl ::= "enum" Name "{" cases "}" | "record" Name "{" scalarFields "}"
domain   ::= "Bool" | "Int" "[" signed ".." signed "]" | typeName
carrier  ::= "Bool" | "Int" | enumName
rule     ::= "rule" Name "(" [carrierParams] ")" "->" carrier "=" expr
step     ::= "step" Name ":" expr
feature  ::= ["relation"] "feature" Name "(" [domainParams] ")" ["->" domain] "{" item+ "}"
item     ::= ("assume" | "requires" | "ensures") Name ":" expr
           | "next" Name "=" expr | "result" "=" expr
           | ("unchanged" | "changes") names
invariant ::= "invariant" Name ":" expr
```

Cases, names and scalar field declarations are nonempty comma-separated lists. Fields use `name: domain` with scalar domains only. Both parameter lists use comma-separated `name: type` pairs. Suggested lexical policy for A and B is UTF-8, case-sensitive ASCII identifiers starting with a letter, followed by letters, digits or underscores. Reserve all grammar keywords, types, `pre`, `post`, `true` and `false`. Use canonical decimal integers, no leading zeros or negative zero. A minus in literal position precedes a nonzero numeral. There is no unary minus on arbitrary expressions. Multiplication is non-associative and direct nesting of products is excluded even with parentheses. In infix position it always means subtraction. Multi-character operators use longest match.

From tightest binding to loosest use calls and projections, `not`, literal multiplication, left-associative addition and subtraction, one comparison, `and`, `or`, right-associative `=>`, non-associative `<=>`, and `if p then a else b`. Require an else branch. Parenthesize nested conditionals. Parentheses can group any expression. Reject `a < b < c`. Require `not (a < b)` for a negated comparison. Comments, file headers and line continuation outside grouping are undecided.

## B · Significant indentation

A colon at the end of a header opens a block exactly two spaces deeper. Reject tabs, unmatched dedents, empty blocks and inconsistent nesting. Blank lines have no structural effect. The colon after a label stays on the same line as its expression. Retain A's expression grammar and keyword set to isolate the cost of layout.

```text
system Counter:
  state n: Int[0..2] = 0
  feature inc():
    requires room: pre.n < 2
    next n = pre.n + 1
    ensures grows: pre.n < post.n

system Transfer:
  state a: Int[0..10] = 10
  state b: Int[0..10] = 0
  invariant total: a + b == 10
  feature move(m: Int[1..10]):
    requires funds: m <= pre.a
    next a = pre.a - m
    next b = pre.b + m
    ensures credit: post.b - pre.b == m

system Risk:
  rule fits(x: Int, y: Int) -> Bool = x + y <= 10
  feature approve(held: Int[0..10], lots: Int[1..10]) -> Bool:
    result = fits(held, lots)
    ensures cap: result => held + lots <= 10

system Access:
  feature read(auth: Bool, owner: Bool) -> Bool:
    result = auth and owner
    ensures private: result => (auth and owner)

system Door:
  state open: Bool = false
  feature enter():
    requires closed: not pre.open
    next open = true
    ensures opened: post.open
  feature close():
    requires opened: pre.open
    next open = false
    ensures closed: not post.open

system Robot:
  feature move(fresh: Bool, clear: Bool, request: Bool) -> Bool:
    assume sample: fresh
    result = request and clear
    ensures interlock: result => clear
```

A mistaken dedent of `ensures credit` puts it at system scope. Diagnose the misplaced clause and show the feature header it escaped. Formatting a malformed layout requires human intent. Do not guess which block should own it.

## C · Mathematical declarations and labeled equations

A system starts with `SYSTEM` and ends with `END`. Each `OP` ends at the next `OP` or `END`. System declarations must precede operations. Each line is one declaration. `∈` binds a domain, `≜` defines a value, `=` tests equality, `′` marks a candidate field and `out` denotes the result. Bare fields denote current state, including inside invariants. `𝔹` and `ℤ` denote the Boolean and integer carriers. `ℤ[l..h]` denotes the closed interval of integers. `⊤` and `⊥` are true and false here. `¬`, `∧`, `∨`, `⇒`, `⇔` and `≤` have the same precedence as their A counterparts. Labels in square brackets preserve property identity.

```text
SYSTEM Counter
  VAR n ∈ ℤ[0..2] ≜ 0
  OP inc()
    PRE[room] n < 2
    n′ ≜ n + 1
    POST[grows] n < n′
END

SYSTEM Transfer
  VAR a ∈ ℤ[0..10] ≜ 10
  VAR b ∈ ℤ[0..10] ≜ 0
  INV[total] a + b = 10
  OP move(m ∈ ℤ[1..10])
    PRE[funds] m ≤ a
    a′ ≜ a - m
    b′ ≜ b + m
    POST[credit] b′ - b = m
END

SYSTEM Risk
  DEF fits(x ∈ ℤ, y ∈ ℤ) → 𝔹 ≜ x + y ≤ 10
  OP approve(held ∈ ℤ[0..10], lots ∈ ℤ[1..10]) → 𝔹
    out ≜ fits(held, lots)
    POST[cap] out ⇒ held + lots ≤ 10
END

SYSTEM Access
  OP read(auth ∈ 𝔹, owner ∈ 𝔹) → 𝔹
    out ≜ auth ∧ owner
    POST[private] out ⇒ (auth ∧ owner)
END

SYSTEM Door
  VAR open ∈ 𝔹 ≜ ⊥
  OP enter()
    PRE[closed] ¬open
    open′ ≜ ⊤
    POST[opened] open′
  OP close()
    PRE[opened] open
    open′ ≜ ⊥
    POST[closed] ¬open′
END

SYSTEM Robot
  OP move(fresh ∈ 𝔹, clear ∈ 𝔹, request ∈ 𝔹) → 𝔹
    ENV[sample] fresh
    out ≜ request ∧ clear
    POST[interlock] out ⇒ clear
END
```

Use exact operator code points with no confusable aliases. The prime is U+2032. A pasted ASCII apostrophe should produce a targeted diagnostic. The mathematical notation increases the cost of plain keyboard entry and makes a missing prime hard to spot. Its equations remain deterministic definitions, despite visual similarity to arbitrary relations.

## Additional stress cases for candidate A

The six matched examples above test deterministic models. These separate examples exercise the revised design. In B use the corresponding block headers and indentation. C can express relations with `REL` and frames with `CHANGES` and `UNCHANGED`. Detailed type declaration syntax outside A remains open.

### Permit several decisions

```text
system Scheduler {
  state pending: Int[0..10] = 4
  state active: Bool = true
  step draining: post.pending <= pre.pending
  relation feature grant() -> Int[1..10] {
    requires work: pre.active and 0 < pre.pending
    changes pending
    unchanged active
    ensures accounted: post.pending + result == pre.pending
  }
}
```

A grant of 1 leaving 3 and a grant of 4 leaving 0 both conform from the initial state. A change to `active` violates the frame regardless of the count. A missing observation gives no decision. The contract supplies no allocation algorithm.

### Check a clock assumption and an enum

```text
system Entry {
  enum Mode { Closed, Open, Locked }
  record Event { now: Int[0..99], unlock: Bool }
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
```

From the initial state, a tick with `now = 4` and `unlock = true` permits entry. After entry, a sample at 3 fails `sample`. A sample at 4 is permitted. Only the abstract time order is specified.

### Preserve an arithmetic policy

```text
system Price {
  feature quote(cents: Int[0..1000000]) -> Int[0..1000000] {
    result = if cents < 10000 then cents else cents - div_floor(10 * cents,100)
    ensures policy: result == (if cents < 10000 then cents else div_floor(9 * cents + 9,10))
  }
}
```

At 9,999, 10,000 and 10,001 cents expect 9,999, 9,000 and 9,001. The independently phrased postcondition rounds the net upward. This illustrates fixed-rate arithmetic. The external binding still has to supply currency and scale. It is not a lossless import of Draft 3 Money.

## Comparison

These are design hypotheses. No parser or AI-generation benchmark has been built.

| Criterion | A · Braces | B · Indentation | C · Mathematical |
| --- | --- | --- | --- |
| Human readability | Visible owner and explicit state versions, more delimiters | Fewest block markers, clear in a stable editor | Concise pre/post relations, requires symbol fluency |
| AI generation reliability | Local delimiter balance is easy to test, dropped closing brace still possible | Whitespace changes in prompts or patches may move clauses | Confusable primes and translated operators can change meaning |
| Parser complexity | Explicit nesting plus line boundaries | Adds layout stack, blank-line and continuation rules | Adds precise Unicode token set and operation terminators |
| Grammar ambiguity | Distinct equality and definition tokens, explicit scope | Colon needs context, lexing must preserve significant spaces | Equality separated from definition, loss of a prime may still typecheck |
| Formal semantics | Direct mapping to named equations | Identical tree after layout resolution | Direct mapping to graph notation, no implicit solver |
| Error diagnostics | Cite opening delimiter and missing equation | Show indentation column and intended owner candidates | Show actual code point and legal phase of primed field |
| Formatting consistency | Can normalize indentation without changing owner | Layout constrains formatting and snippet reindentation | Alignment optional, font and normalization need tests |
| Composability | Balanced fragments move together | Moving a block requires rebasing its indentation | Flat sections make fragment boundaries significant |
| Long-term extension | New declarations can be delimited locally | Nested constructs need layout interaction rules | Additional operators require precedence and glyph policy |
| Backward compatibility | Rewrite repository examples with explicit braces | Rewrite with significant whitespace | Rewrite with reliable Unicode transport |

**Working preference.** Take A to review because explicit ownership and full state names make missing frames, moved clauses and pasted fragments easier to diagnose. Keep C as a useful review notation. B merits preference if evidence shows fewer authoring errors in layout-preserving workflows. Shipping three equivalent grammars would multiply compatibility work.

## Preliminary comparison on the six shared examples

A text comparison of the example blocks found 57 lines for A, 44 for B and 50 for C, including blank lines. Removing the 13 lines containing only closing braces from A and changing each block opener to a colon reproduces B exactly. All three blocks cover the same six systems. This is a comparison of the source examples, not a study of author or agent performance.

The following edits isolate what an author could accidentally change. The outcomes follow from the proposed rules. No parser was used.

| Edit | A | B | C |
| --- | --- | --- | --- |
| Dedent Transfer's credit claim one level | Stays inside the feature | Invalid at system scope | Remains inside the current operation |
| Drop the distinction between old and new balances in the credit claim | `pre.b - pre.b == m` typechecks and fails for a positive transfer | Same as A | Losing one prime produces `b - b = m` with the same failure |
| Omit the counter's bound guard | Third increment fails the range check | Same | Same |
| Replace the robot command with an unconditional false decision | The interlock alone still passes | Same | Same |

A makes ownership robust to reindentation. B removes closing lines. C compresses state references but makes a one-character edit consequential. None protects against a weak claim. Keep independent positive and negative cases in every version. [SIP 0003](../../proposals/0003-native-source.md) records the proposed grammar for A.

**Authoring experiment still open.** Give the same six tasks and boundary changes to independent authors and agents under matched conditions. Randomize presentation, record first-attempt validity, correct outcome predictions, wrong-owner clauses, undetected semantic changes, repair time and formatting stability. Include an omitted credit, a lost prime, a moved requirement, a dropped guard, a reversed cap and a stale sample. Compare normalized equations, labels and every finite decision against the same oracle. Treat a silently changed promise as more serious than a rejected parse. Revisit the recommendation before adopting a grammar. All candidates use `.scon`.
