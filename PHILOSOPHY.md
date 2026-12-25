# SCON philosophy

**Declare. Constrain. Verify.**

Implementations change. A contract should still tell a future reader what was promised, under which conditions and how to challenge the claim.

These principles guide the [language foundation review](proposals/0002-language-foundation.md). The [versioned drafts](SPECIFICATION.md) remain authoritative for existing documents.

1. **Intent over implementation.** Say when the discount starts and how to round it. Leave the choice of database, transport and algorithm to the implementer.
2. **Declarative over imperative.** Describe a transfer as a relation between two balances before and after one step. Neither debit nor credit happens first in the model.
3. **Simplicity over unnecessary expressiveness.** Require a concrete example that the smaller language cannot express, a precise meaning and a rejection test before adding a construct. SCON is for system contracts. General-purpose programming belongs in implementations.
4. **Formal semantics over ambiguous interpretation.** Define the domain, evaluation order, rounding, equality and every observable failure. Two readers should agree at the boundary where a rule changes.
5. **Explicit over implicit.** Name the state that remains unchanged. Declare bounds, input sources and units. Never infer a currency, default authorization, clock or rounding convention from a host.
6. **Composition over duplication.** Give shared definitions one meaning and a stable identity. Pin external dependencies by exact bytes. Show how callers meet obligations at every reachable call.
7. **Verification over trust.** Publish the precise question, artifact, premises and method. Keep a failing example alongside a successful one. A checked translation can preserve a defect.
8. **Language and platform independence.** Define observable values and results without relying on a particular parser, machine word, prover or runtime. Give people, agents, compilers and checkers the same independently testable rules.
9. **Explicit assumptions and guarantees.** Identify who supplies each fact and who owes each result. An assumption about a sensor needs its own evidence. A convenient assumption must never hide a provider failure.
10. **Explicit uncertainty.** Preserve missing observations, exclusions, unsupported cases, incomplete searches and unproved claims separately. A denied request can be a successful policy decision. An unanswered request cannot establish a denial.
11. **Longevity over technology trends.** Archive specifications, snapshots, examples, bindings and evidence together. Version changes to meaning and preserve the ability to explain earlier decisions.

## A test for every proposal

Can a reviewer predict the outcome at a boundary, explain a counterexample and tell which claims remain open without installing the original toolchain? Can a second implementation reproduce that judgment from the published rules? If either answer is unclear, improve the semantics before expanding the language.
