---
layout: default
title: Risk policy architecture
parent: Development
description: "Explains which parts classify a plan with a project's risk policy, how a request runs, and what must hold."
audience: "Contributors changing risk policy evaluation, its consumers or its contract"
---

# Risk policy architecture

tfui classifies each planned resource mutation with a risk policy the project selects, written in Rego and evaluated by an
embedded Open Policy Agent (OPA). A plugin only asks: the host loads the policy, plans when it must, evaluates and drops
stale results.

The interface that policy authors and scripts rely on is the [v1 contract](../reference/risk-policy-contract.md). Why Rego,
and why each mutation is classified alone with no fallback, are in
[ADR-0024](../adr/0024-embed-rego-for-risk-policies.md) and
[ADR-0025](../adr/0025-classify-resource-mutations-explicitly.md), with the options that lost. The contract is the part that
is hard to change: projects write policies and automation against it.

## Parts

| Part | Code | What it does |
| --- | --- | --- |
| Evidence builder | `internal/terraform/policy_evidence.go` | Turns `terraform show -json` into one tagged input per mutation. A deferred or malformed change fails all of it. |
| Source selection | `internal/config/risk_policy.go` | Finds the policy of the active directory and workspace; without `risk_policy`, the built-in one. |
| Snapshot and compile | `internal/riskpolicy` | Reads the source once, with a digest, and compiles it against the allowed builtins. A test compares the full set of builtins, so an OPA upgrade that changes it fails. |
| Evaluator | `internal/riskpolicy` | Evaluates each mutation alone and validates the result. |
| Coordinator | `internal/riskassess` | Runs a request from policy to result, and caches it. |
| Plan review | `internal/planreview` | Numbers requests, and ends them when the plan is invalidated or the Context changes. |
| Consumers | `plugins/plan`, `risk`, `blastradius`; `cmd/tfui/risk_command.go` | Ask, and keep only the result with their pending ID. Risk also compares thresholds and writes the report. |

## A request

```mermaid
sequenceDiagram
  participant P as Plugin
  participant A as App
  participant C as Coordinator
  participant T as Terraform
  P->>A: RequestAssessment(summary or nil)
  A-->>P: AssessmentID (pending)
  A->>C: Request
  Note over C: Load the policy source
  alt Source invalid
    C-->>A: Unavailable
  else Cached for the same plan, source and Context
    C-->>A: Cached assessment
  else
    Note over C: Compile the policy
    opt No summary
      C->>T: plan
    end
    Note over C: Evaluate each mutation, then load the source again
    C-->>A: Assessment, or source_changed
  end
  alt Still current
    A-->>P: RiskAssessedEvent
  else Plan invalidated or Context changed
    Note over A: Result dropped
  end
```

The policy loads and compiles before any plan, so a broken policy never starts terraform.

## What must hold

- **A failure never reads as a neutral result.** The plan stays reviewable with risk marked unavailable, and `tfui risk`
  returns an error. Blast Radius shows a module as unavailable when one of its rows has no classification, never as zero.
- **Assessing never plans again** for a plan the plugin already holds.
- **Cancellation is per requester.** With one shared cancel, leaving a plugin cancels the
  request of another ([#138](https://github.com/lmarqs/terraform-ui/pull/138)).
- **Only a usable assessment is cached.** A cached failure would answer every retry
  ([#157](https://github.com/lmarqs/terraform-ui/pull/157)).
- **A row is an address and a deposed key.** A replacement's deposed object has the address of the new one
  ([#151](https://github.com/lmarqs/terraform-ui/pull/151)).
- **An assessment without a plan to run is not `Busy()`.** If it were, it would block navigation
  ([#130](https://github.com/lmarqs/terraform-ui/pull/130)).

## Cost

Embedding OPA adds 15.0–16.2MiB to the binary. The median evaluation takes 23µs per mutation, measured with a small policy on
Linux/amd64 ([D-03c](https://github.com/lmarqs/terraform-ui/blob/research/risk-plugin/docs/development/risk-policy-evidence/release-costs.md)).
A slow policy stops only when the user leaves or the Context changes; there is no time limit.
