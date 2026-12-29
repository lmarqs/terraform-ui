---
layout: default
title: Testing Strategy
parent: Development
nav_order: 2
seo:
  description: Behavioral testing standard, conventions, and layered test architecture
description: "Sets the rules for tests: what to test at which level, naming and the TDD cycle."
audience: "Contributors writing or reviewing tests"
---

# Testing Strategy

Every test asserts what the user sees; coverage follows. Pick the level from what you changed:

| You changed… | Write… |
|---|---|
| Plugin logic: a state transition, an event, a command | A unit test beside the code, built on the [harness](#plugin-test-harness) |
| What a plugin renders in one state | A [golden test](#golden-tests) |
| Routing between plugins: navigation, events reaching the header | An app test in `internal/ui/` |
| The terraform command a key records, or a flow through the TUI | A [tape](#macro-tests) |
| Service code or CLI flag handling against real terraform | An [integration test](#integration-tests) |

## Rules

- **Write the failing test first**, and check that it fails because the behavior is missing. A compile error is not that
  failure.
- **Assert an outcome.** A test that only runs a path, checks that `cmd != nil` or counts mock calls passes while the
  behavior is wrong. Execute a returned `tea.Cmd` and check what it does.
- **Never write a test for coverage.** `mise run test:coverage` requires 100% outside `cmd/` and `internal/terraform/exec`.
  A line that no behavior reaches should go: [code exists for something a user does today](../decisions/thin-interface-over-terraform.md).
- **Name a test after the behavior**, as `Test{Subject}_{Given/When}_{Expected}`:
  `TestFrame_GivenLoading_EnterKey_ShouldBeIgnored`. A test file is named after its subject, never after a method such as
  `coverage_test.go`.
- **Prefer a table** when one rule takes several inputs.

```go
// Bad: passes even if the command does the wrong thing
func TestRefresh(t *testing.T) {
    if p.Refresh() == nil { t.Error("nil") }
}

// Good: says what the user sees
func TestRefresh_ShouldResetAndStartLoading(t *testing.T) {
    p, _ := newTestPlugin(&sdktest.MockService{})
    p.status = sdk.StatusDone

    cmd := p.Refresh()

    if p.status != sdk.StatusLoading {
        t.Errorf("status = %v, want Loading", p.status)
    }
    if cmd == nil {
        t.Fatal("Refresh() should return a fetch command")
    }
}
```

`mise tasks` lists the test tasks. The done check, which must pass before a change is done, is in
[AGENTS.md](https://github.com/lmarqs/terraform-ui/blob/main/AGENTS.md#quick-reference).

## Plugin Test Harness

A plugin test builds its dependencies with `sdktest.NewDeps(svc)` (`pkg/sdk/sdktest/testdeps.go`) and calls `Init`.
`Init` is where a plugin binds its service, logger, Context getter and pin functions (`PluginBase.InitBase`), so a
plugin used without it, or with a `PluginDeps` built by hand, is not the plugin the app runs.

```go
func newTestPlugin(svc sdk.Service) (*Plugin, *sdktest.PluginDepsHarness) {
    h := sdktest.NewDeps(svc)
    p := New(svc).(*Plugin)
    p.Init(h.Deps)
    return p, h
}
```

| Field | Holds |
|-------|-------|
| `h.Ctx` | The `*sdk.Context` that `deps.Context()` returns; set `h.Ctx.Pins` to simulate existing pins |
| `h.PinRequests` | Every address passed to `deps.Pin()` |
| `h.ClearPinsCount` | How many times `deps.ClearPins()` ran |
| `h.AssessmentEvent` | The `RiskAssessedEvent` that the Cmd returned by `deps.RequestAssessment()` emits, with `Request` set to the ID that call returned |
| `h.AssessmentRequests` | The summary of every `deps.RequestAssessment()` Cmd that ran |
| `h.InvalidatePlan()` | Makes `deps.PlanCurrent()` answer false for every run up to the last assessment requested, and true for later ones; it sends the plugin no event |
| `h.PlanEvent` | The `PlanFetchedEvent` that the Cmd returned by `deps.RequestPlan()` emits, with `Request` set to the ID that call returned |
| `h.PlanRequests` | How many `deps.RequestPlan()` Cmds ran |
| `h.SettingsError` | What `deps.ReloadSettings()` returns |

The harness records pin requests without replaying them onto `h.Ctx`: a test that needs the next snapshot to show a
pin sets `h.Ctx.Pins` itself. Execute a returned `tea.Cmd` before asserting its side effects.

`sdktest.MockService` stands in for terraform: set only the function fields your test needs. The others return zero values,
and each call is recorded, as in `WorkspaceSelectCalls`. Do not write a mock per package.

```go
svc := &sdktest.MockService{
    WorkspaceListFn: func(context.Context) ([]string, error) { return []string{"default", "staging"}, nil },
    WorkspaceFn:     func(context.Context) (string, error) { return "staging", nil },
}
```

## Golden Tests

A golden test compares `View()` with a file in `testdata/golden/`, named after the test. Write one for each state a plugin
can show: loading, error, empty, done.

```go
func TestView_Given_Loading_ShouldRender_LoadingMessage(t *testing.T) {
    p := newGoldenPlugin()
    p.status = sdk.StatusLoading

    sdktest.AssertGolden(t, p.View(80, 18))
}
```

After a change you intended, update the files and read their diff:

```bash
go test ./plugins/workspace/ -run TestView -update
```

## Macro Tests

A tape presses keys in tfui under `--macro`: terraform never runs, reads come from fixtures, and changes are recorded as
commands. The language is in [Macro language](../reference/macro-language.md). Tapes are in `tests/fixtures/tapes/`:

| Folder | Use it to test | What asserts | Run with |
|---|---|---|---|
| `macro/` | The command a key records, or what it makes a plugin show. Use this one when in doubt. | A case in `tests/integration/macro_test.go` | `mise run test:integration` |
| `smoke/` | A flow through the release binary | `assert view` lines in the tape; no Go code | `mise run build && mise run test:macro` |
| `compat/` | The command a CLI flag records | A `TestCompat_*` function in `tests/integration/compat_test.go` | `mise run test:integration` |

Common mistakes:

- Writing the tape inside the Go test. Put it in a file and set `tapeFile`.
- Waiting for terraform's output. Terraform does not run, so wait for what a plugin shows.
- Writing a screenshot to an absolute path. Use a relative one and set `cwdFunc`, so that the binary runs in `t.TempDir()`.
- Expecting `terraform apply` and a line end. Apply records `terraform apply <planfile>`.

## Integration Tests

Tests in `tests/integration/` (build tag `integration`) run the built binary against real terraform, which must be on
`PATH`. Several runs can go at once, so a test runs terraform only in a copy of a fixture, made with `copyFixture`.

A fixture is a directory in `tests/fixtures/` for one scenario. It uses only the `hashicorp/local` provider, so it needs no
credentials. A scenario that starts from existing resources commits its `terraform.tfstate`.
