---
layout: default
title: "Terraform Plan Changes Grouped by Risk Level"
id: risk
key: R
seo:
  description: "Group Terraform plan changes by risk level, critical, high, medium, low or none, with an overall assessment and the reason behind each classification."
description: "Describes how Risk Analysis gives each planned change a level, and how to fail a pipeline on it."
audience: "Reviewers of terraform plans who want to know why a change has its level, or to fail CI on it"
category: analysis
default_enabled: true
---

# Risk Analysis

See a plan's changes grouped from critical to low, each with the reason for its level, so you read the dangerous ones
first. Risk only informs: it changes no plan and blocks no apply.

![Risk Analysis]({{ site.baseurl }}/assets/demo/risk-analysis.gif)

| To | In tfui | On the command line |
|---|---|---|
| Group a plan's changes by risk | Press `R` | `tfui risk` |
| Read why a change got its level | `R`, move to the change, `Enter` | `tfui risk -ci` |
| Fail a pipeline on risky changes | — | `tfui risk -ci -risk-threshold high` |

## How a level is decided

A set of rules, the risk policy, gives each change its level. The policy built into tfui looks at the action and the
resource type:

| Resource type | Create | Update | Delete or replace |
|---|---|---|---|
| Data and encryption keys, such as `aws_db_instance`, `aws_s3_bucket` and `aws_kms_key` | medium | high | critical |
| Access, network and compute, such as `aws_iam_role`, `aws_vpc` and `aws_lambda_function` | medium | high | critical |
| Security rules, DNS and messaging, such as `aws_security_group`, `aws_route53_record` and `aws_sqs_queue` | low | medium | high |
| Every other type, such as `aws_instance` | low | low | medium |

[`builtin.rego`](https://github.com/lmarqs/terraform-ui/blob/main/internal/riskpolicy/builtin.rego) lists every type,
for AWS, Google Cloud and Azure.

An update of an `aws_lambda_function` is always high. The reason says whether the plan changes the code source
(`filename`, `image_uri`, `source_code_hash` or an `s3_` field), changes only other settings, or cannot tell. A changed
code source does not prove that the code itself differs.

Reads, outputs, resources that terraform only drops from its state, and moves and imports that change nothing else get no
level. The report lists them as `not assessed`.

If these levels do not fit your project, [write your own policy](../guides/risk-policy-authoring.md). It replaces the
built-in one whole.

## In tfui

Press `R` on Home or over [another view](../reference/keys.md#risk-phantom-changes-and-blast-radius). Risk uses the plan
you reviewed; without one, it runs `terraform plan`. Each row shows the change, the reason and the first attributes that
differ.

| Key | What it does |
|-----|--------------|
| `Enter` | Shows the whole diff and every reason; sensitive values stay hidden |
| `Ctrl+r` | Tries again after an error |

The [keys that work in every view](../reference/keys.md) work here too. After you edit a policy, close Risk
and press `R` again to see the new levels.

| The view shows | It means |
|---|---|
| `Risk: high`, or another level | Every change got a level, and this is the highest |
| `No eligible mutations` | The plan has nothing that gets a level |
| `Risk unavailable: 1 of 3 eligible mutations failed` | The policy gave a change no valid level. It is listed first, and the plan has no level |
| `risk unavailable:` and a code | The policy or the plan has an error. [What each code means](../reference/risk-policy-contract.md#error-codes) |
| `Plan failed` | You loaded a plan that failed, so changes may be missing. Those it has keep their level, but the plan has none |

[Plan](plan.md) and [Blast Radius](blastradius.md) show the same levels.

## Fail a pipeline on a level

```bash
terraform plan -out tfplan.out
terraform show -json tfplan.out | tfui risk -ci -plan - -risk-threshold high
```

tfui prints the report, and exits 3 when the highest level is `high` or above. An error, such as a broken policy, a
change without a level or a plan that failed, exits 1 with no report, whatever the threshold.

`-json` prints the report as JSON; the [I/O contract](../reference/cli-io-contract.md#risk-report) has its fields and
every exit code. Without `-plan`, `tfui risk` runs `terraform plan` itself.

## Configuration

```hcl
# tfui.hcl
defaults {
  risk_policy = "policies/team"
  plugin "risk" {
    threshold = "high"
  }
}
```

| Setting | What it does |
|---|---|
| `risk_policy` | Selects your own policy. A member or a workspace [can have another](../reference/risk-policy-contract.md#source-selection) |
| `threshold` | The level from which `tfui risk` exits 3: `none`, `low`, `medium`, `high`, `critical`, or `off`, the default. `-risk-threshold` overrides it |

With `none`, every plan with an assessed change exits 3.
