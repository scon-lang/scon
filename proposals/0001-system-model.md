# SIP 0001 · A system model beyond pure calls

**Proposed for discussion.** No syntax, identifier or runtime behavior is reserved. Current parsers must continue rejecting unknown fields.

The batch-limit example computes a size from a queue depth. To specify a scheduler, a future contract would also need to say who may admit work, how pending work changes and what happens if tasks arrive during admission.

| Concept | Existing building block | Open design question |
| --- | --- | --- |
| System declarations, features and capabilities | Named typed rules | Which operations must a provider expose and how are optional features discovered? |
| State and transitions | Record values and predicates over one call | How are initial states, event order, atomicity and rejected transitions represented? |
| Permissions and authorization | Caller-supplied input and requirements | What authority establishes identity and how does a grant expire? |
| Composition, assumptions and guarantees | Pinned calls and local obligations | How can a provider discharge a caller's assumptions across a trace? |
| Temporal properties | Explicit UTC values | Which clock, sampling interval and fairness assumptions apply to a deadline? |
| Physical units and constraints | Exact scaled numbers and currency checks | How are dimensions, tolerance, sensor error and unknown measurements propagated? |
| Verification evidence | Separate JSON reports | How can a reader bind results to a system boundary and distinguish one observed trace from a theorem? |

Start with three traces for a queue containing 257 tasks. An authorized admission removes 256 and leaves one. A rejected request leaves 257. A concurrent arrival needs an explicit ordering rule before its result can be judged. Record assumptions, observable outcomes and ambiguity for each case before choosing a notation.
