---
name: tfui-cli-ux
description: "Which docs section covers which part of tfui's command line: flags, modes, output channels, exit codes, interrupts, tfui.hcl. Use before editing cmd/ or a plugin's Input, Stdout, Stderr or ExitCode."
---

# CLI UX: where to look

Read `docs/decisions/thin-interface-over-terraform.md` first, then the row your change touches.

| Change | Read |
|--------|------|
| Headless or standalone run | `docs/reference/cli-io-contract.md`: Modes |
| What goes to stdout or stderr | `docs/reference/cli-io-contract.md`: Full I/O Table |
| An exit code, a signal | `docs/reference/cli-io-contract.md`: Exit Codes |
| A command or flag, `--`, the terraform binary | `docs/reference/cli-reference.md` |
| A flag's design, an error message | `docs/reference/cli-ux.md`: Flags, Error messages |
| A confirmation without a terminal | `docs/reference/cli-ux.md`: Headless runs |
| `-plan`, `-state` | `docs/reference/cli-reference.md`: Pre-seeded data |
| `-macro`, `-record` | `docs/reference/macro-language.md` |
| A `tfui.hcl` setting | `docs/guides/configuration.md` |
| Risk report or its errors | `docs/reference/cli-io-contract.md`: Risk report |
| Risk threshold | `docs/plugins/risk.md` |
| What a risk policy gets, returns or can use; `risk_policy` | `docs/reference/risk-policy-contract.md` |
