# SCON roadmap

SCON is experimental. Progress depends on reproducible evidence. These milestones carry no release dates.

| Stage | Work | Exit check |
| --- | --- | --- |
| Current drafts | Pure functions, typed imports, named guarantees, MCP, scalar Lean and cross-language experiments | Replay positive and negative fixtures on recorded local toolchains |
| Portable core | Publish a versioned semantics bundle with accepted and rejected vectors for every operator and error | An independent typed evaluator agrees on outputs, exclusions, failures and pins |
| Evidence interchange | Specify a versioned format for assumptions, artifact identity, tool versions, coverage and proof scope | A second reader can distinguish violations, open obligations and missing work without invoking the original producer |
| System model | Evaluate [SIP 0001](proposals/0001-system-model.md) using explicit state, events, permissions and composition | Two independent models agree on accepted transitions and rejected traces |
| Time and measurement | Propose clocks, sampling, units, uncertainty and temporal properties | Boundary fixtures cover deadlines, conversions, measurement intervals and unknowns |
| Wider assurance | Investigate checks on generated programs and the deployment binding | Identify each checked artifact and every remaining trusted step |

Software systems, financial infrastructure and distributed systems provide initial candidates for composition and replay. AI agents raise questions about delegated authority. Robotics, automotive, industrial and aerospace systems require explicit environment models and independent domain review. These are research directions. No safety certification is implied.
