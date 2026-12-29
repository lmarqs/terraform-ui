---
layout: default
title: Testing Strategy
seo:
  description: Which kind of test a change to tfui needs, the rules every test follows, and how to write each kind
description: "Says which kind of test a change needs, which rules every test follows, and how to write each kind."
audience: "Contributors writing or reviewing tests"
---

# Testing Strategy

Test what the user sees. What you changed decides the kind of test:

| You changed | Write |
|---|---|
| What a plugin does: a state transition, an event, a command | A unit test beside the code, with the [harness](#plugin-tests) |
| What a plugin draws in one state | A [golden test](#golden-tests) |
| How plugins reach each other: navigation, events in the header | An app test in `internal/ui/` |
| The terraform command that a key records, or a flow through several views | A [tape](#tapes) |
| How tfui calls terraform, or a flag of the command line | An [integration test](#integration-tests) |

`mise tasks` lists the commands that run them.

## Rules

- **Write the test first, and see it fail** because the behavior is missing. A compile error is not that failure.
- **Assert an outcome.** A test that only checks `cmd != nil` or counts calls passes while the behavior is wrong. Run the
  returned `tea.Cmd` and check what it does.
- **Never write a test for coverage.** `mise run test:coverage`, which CI runs, fails on any untested statement outside
  `cmd/` and `internal/terraform/exec`. Delete a line that no behavior reaches:
  [code exists for something a user does today](../decisions/thin-interface-over-terraform.md).
- **Name a test after the behavior**, such as `TestFrame_GivenLoading_EnterKey_ShouldBeIgnored`, and a test file after
  its subject, never `coverage_test.go`.
- **Use a table** when one rule takes several inputs.

## Plugin tests

Build the plugin with `sdktest.NewDeps` and call `Init`, as the app does:

```go
func newTestPlugin(svc sdk.Service) (*Plugin, *sdktest.PluginDepsHarness) {
    h := sdktest.NewDeps(svc)
    p := New(svc).(*Plugin)
    p.Init(h.Deps)
    return p, h
}
```

The harness records what the plugin asks of the app, such as `h.PinRequests`, and does not carry it out: to simulate a
pin, set `h.Ctx.Pins`. The comments in `pkg/sdk/sdktest/testdeps.go` describe every field.

`sdktest.MockService` stands in for terraform. Set only the functions that your test needs; the others return zero
values:

```go
svc := &sdktest.MockService{
    WorkspaceListFn: func(context.Context) ([]string, error) { return []string{"default", "staging"}, nil },
}
```

## Golden tests

A golden test compares what a plugin draws with a file in `testdata/golden/`. Write one for each state: loading, error,
empty, done.

```go
func TestView_Given_Loading_ShouldRender_LoadingMessage(t *testing.T) {
    p := newGoldenPlugin()
    p.status = sdk.StatusLoading

    sdktest.AssertGolden(t, p.View(80, 18))
}
```

To create the files, or to update them after an intended change, add `-update`. Then read their diff:

```bash
go test ./plugins/workspace/ -run TestView -update
```

## Tapes

A tape is a file of keys that tfui plays [without running terraform](../reference/macro-language.md). Tapes are in
`tests/fixtures/tapes/`:

| Folder | Tests | What asserts | Run |
|---|---|---|---|
| `macro/` | The command that a key records, or what a view then shows. Use this one when in doubt | A case in `tests/integration/macro_test.go` | `mise run test:integration` |
| `smoke/` | A flow through the release binary | `assert view` lines in the tape. A case in `macro_test.go` can play the same tape to check the commands it records | `mise run build && mise run test:macro` |
| `compat/` | The command that a flag records | A `TestCompat_*` function in `tests/integration/compat_test.go` | `mise run test:integration` |

Wait for what a view shows, never for terraform's output. For a screenshot, use a relative path and set `cwdFunc` in the
test case, so the file lands in a temporary directory.

## Integration tests

Tests in `tests/integration/` run the built binary against real terraform. Copy the fixture with `copyFixture` first, so
that parallel runs do not share a state.

A fixture is a directory in `tests/fixtures/` for one scenario. Use only the `hashicorp/local` provider, which needs no
credentials. To start from existing resources, commit the `terraform.tfstate`.
