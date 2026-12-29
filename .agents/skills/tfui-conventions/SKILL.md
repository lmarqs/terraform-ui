---
name: tfui-conventions
description: "tfui coding conventions: naming of plugins, messages and events, testing rules, and what speculative code looks like. Use before writing, reviewing or planning Go code in cmd/, pkg/, internal/ or plugins/."
---

# tfui conventions

Domain words come from `CONTEXT.md`.

## Naming

- Plugin IDs: lowercase, one word (`"state"`, `"forceunlock"`)
- Messages: `{Subject}{Verb}Msg` (`StateDeletedMsg`)
- Events: `{Subject}{Verb}Event` (`ContextChangedEvent`)
- Plugin type `Plugin`, constructor `New(svc sdk.Service) sdk.Plugin`

## Tests

`docs/development/testing.md` has the rules, the layers and examples.

- The `test-writer` agent writes the failing test before the code.
- A plugin test builds its dependencies with `sdktest.NewDeps(svc)`, calls `Init` and stubs terraform with
  `sdktest.MockService`.
- A test covers something a user can reach. When only a test reaches a line, delete the line.

## No Speculative Code

`docs/decisions/thin-interface-over-terraform.md` has the rule. Ask of each piece of code: who needs this, doing what?
What does terraform do if we delete it? When the answers are "nobody we know" or "the same, or a clear error", delete
it. Code that fails this test looks like:

- **A check terraform makes itself**: `if planFile != "" && targets != nil { return err }`, or a range check on
  `parallelism`. Pass both on; terraform answers.
- **A flag valid only without another flag.** Flags combine freely.
- **A nil guard for a value that is always set**: `if p.PinFn == nil`, when `InitBase` sets it.
- **An error path the types or the call graph make unreachable.**
- **A flag, option or setting no user asked for**: `-outputs` to load outputs from a file, because `-plan` and `-state`
  exist.
- **An abstraction for a future need**: an interface around one implementation, "for testability", when the test already
  works.
- **A shim for a finished migration**: a dead field, or an error that names an option removed long ago.
- **A refusal to protect the user from what they asked for.** A confirmation asks once; after a yes, the command runs.
