# SCON philosophy

Implementations are temporary. System intent should be portable. Correctness should be verifiable.

1. **Intent over implementation.** State the observable decision and what would count as a failure. A discount begins at a particular amount even when the pricing engine changes.
2. **Declarative over imperative.** Describe the allowed inputs, relationships and outcomes. Leave execution strategy to the implementation.
3. **Simplicity over unnecessary complexity.** Add a construct when a concrete requirement needs it and independent readers can test its meaning.
4. **Formal semantics over ambiguous interpretation.** Define evaluation, rounding, equality and failure precisely. A boundary case belongs in the specification and conformance tests.
5. **Explicit assumptions and guarantees.** Distinguish what the caller supplies from what the system promises. Record the environment behind each conclusion.
6. **Composition over duplication.** Refer to a reviewed dependency by identity and exact bytes. A caller must meet its dependencies' requirements.
7. **Verification over trust.** Give reviewers a way to replay a disagreement and check a theorem. Keep the model and artifact in the evidence.
8. **Language and platform independence.** Specify values and observable results without invoking host-language defaults. Independent implementations should agree at the boundaries.
9. **Explicit uncertainty.** Report excluded inputs, unsupported operations, timeouts and unproved obligations. Preserve unknowns through every interface.
10. **Longevity over technology trends.** Archive specifications, snapshots, examples and evidence together. Version semantic changes so an old decision remains interpretable.
