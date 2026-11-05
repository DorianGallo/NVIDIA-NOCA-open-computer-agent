# Step ledger

The store keeps every step result and observation and remains the source of truth.
Models no longer receive a raw dump of every observation. `ledger.py` renders a
compact ledger of earlier steps for each role:

| Role | Earlier steps it sees |
|---|---|
| Executor | Every step's outcome, `state` and `facts`. For the steps it depends on, cited evidence (up to 2,000 characters each) and the last 3 observations; for other steps, cited evidence only (240 characters). |
| Planner | Outcome, `state`, `facts` and brief cited evidence for every step. |
| Assessor | Full observations of current-plan steps, which it may cite. Historical steps are compact. |

Failed or interrupted steps also show their last 3 observations. Each entry counts
the observations it omits.

`terminate` takes two optional handoff fields: `state` (what the step left on the
target) and `facts` (exact values later steps need, citing observations). Results
saved before these fields existed decode with empty values.

Executors read full observations of earlier steps with the read-only `step_details`
tool, in 6,000-character pages. Its content is history. A step cannot cite it as
its own evidence (terminate rejects it), and completion checks never accept it.

The ledger's value is the structured handoff between steps: later steps start
from compact, cited facts instead of a raw observation dump.

Executors are told to fix a result that differs from the requested content (for
example, text changed by autocorrect) rather than only report it. The assessor
treats a mismatch a step reports itself as unmet unless later evidence shows it
was corrected.
