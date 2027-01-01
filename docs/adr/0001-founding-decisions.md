---
description: "The decisions lspdev is built on: the metaModel as the source of message shapes, cited rules, proven detection, and exit classes as the contract."
---

# ADR 0001: Founding decisions

- **Status:** Accepted
- **Recorded:** 2027-01-01

## Context

lspdev was built on a small set of rules that were written down across the architecture page, the CLI reference and the contributing guide. This record collects them in one place, so a later change can cite the decision it revises. The decisions predate the record.

## Decisions

| Decision | Reason |
| --- | --- |
| Message shapes come from the vendored official metaModel, never from hand-written structs or a third-party LSP library | A harness with its own idea of a message can only find servers that disagree with the harness |
| Every conformance rule cites the specification section it enforces, with severity taken from MUST, SHOULD and MAY | A reader can check the reasoning, and a wrong rule can be argued against the text |
| Every rule ships with a fault in the lab server, a passing test and a failing test | A rule that has never caught its own fault is not evidence |
| The outcome of a command is an exit class, and JSON output is deterministic | Scripts and coding agents branch on a number instead of interpreting text |
| Exit classes and the JSON envelope match [mcpdev](https://github.com/phillarmonic/mcpdev), with 50 added for budgets | One contract lets the same script or agent drive both tools |
| A result that cannot be decided exits 60, never 0 and never 20 | Reporting it as a pass hides a gap, and reporting it as a failure sends someone after a bug that may not exist |
| Positions are UTF-16 code units unless another encoding was negotiated, and every column goes through `internal/document` | Position errors are common in language servers, so the harness needs one implementation to trust |
| `check` applies code actions to an in-memory copy of the workspace | A conformance run must not rewrite the project it is pointed at |
| In proxy mode, stdout carries LSP traffic and nothing else | One stray line breaks the editor's session |
| Requirement coverage is measured against a committed baseline that can only go up | The documentation can state exactly what is not checked yet |

## Consequences

- Supporting a new protocol revision starts with its metaModel and regenerated types.
- A new rule costs a citation, a fault and two tests before it can be merged. [Writing conformance rules](../contributing/rules.md) has the steps.
- Changing the meaning of an exit class or an envelope field breaks callers of two tools, so it needs a new decision record.

## Related pages

- [Architecture](../contributing/architecture.md)
- [Exit classes](../reference/cli/index.md#exit-classes)
- [Spec coverage](../reference/spec-coverage.md)
