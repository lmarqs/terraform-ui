---
layout: default
parent: Features
title: "Terraform Plan Changes Grouped by Risk Level"
id: risk
key: R
seo:
  description: "Group Terraform plan changes by risk level, critical, high, medium, low or none, with an overall assessment and the reason behind each classification."
description: "Describes how Risk Analysis groups planned changes by risk level."
audience: "Users who know Terraform plans and want to review or report their risk classifications"
category: analysis
default_enabled: true
---

# Risk Analysis

See a plan's changes grouped from critical to low, each with the reason for its level, so you read the dangerous ones first.

![Risk Analysis]({{ site.baseurl }}/assets/demo/risk-analysis.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Group a plan's changes by risk | Press `R` | `tfui risk -ci -plan ./plan.json` |
| Read why a change got its level | `R` → navigate → `Enter` | `tfui risk -ci -plan ./plan.json -json` |
| Fail a pipeline on risky changes | — | `tfui risk -ci -plan ./plan.json -risk-threshold high` |

## In tfui

Press `R` (uppercase) on Home or in any view the Home menu lists to open Risk Analysis. `Esc` returns to the view it
was opened from, which is as you left it, or to Home when it was opened from Home.

Each row shows the action symbol, the address, the reason for the level and the first attribute changes, with a count of the rest. `Enter` shows the full diff and every reason. Unknown values stay marked as unknown, and sensitive values stay hidden.

The cursor moves over resources and skips the group headings.

Opened after Plan, Risk uses the plan you reviewed. With no current plan, tfui runs `terraform plan` for it, with the options and pins `:plan` would use. Risk only reports: to apply, go back to [Plan](plan.md).

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | List & details |
| `PgUp` / `PgDn` | Move by a page | List & details |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | List & details |
| `←` / `→` | Scroll the list horizontally when wrapping is off | List |
| `Ctrl+w` | Toggle wrapping | List |
| `Enter` | Show the selected change's full diff and reasons | List |
| `←` / `→` | Scroll horizontally when wrapping is off | Details |
| `Ctrl+w` | Toggle wrapping | Details |
| `Ctrl+r` | Request the assessment again for the same plan | Plan failed or risk unavailable (not an invalid `-risk-threshold`, which a retry cannot change) |
| `Esc` | Close details; from the list, return to the view Risk was opened from, cancelling a request still loading | Details or list |
| `q` | Close details; from the list, go Home, or quit a standalone `tfui risk`, which tfui [refuses](../reference/keys.md#a-view-started-as-a-command) while terraform plans for it | Details or list |

### Assessment states

| The view shows | It means |
|---|---|
| The highest level, and the changes by level | Every change that counts got a level |
| `No eligible mutations (N changes not assessed).` | The plan has only changes that get no level: reads, no-ops, output changes, and moves or imports that change nothing else |
| Some levels and some failed rows, with no overall level | Part of the plan could not be assessed. You can still open each row |
| Risk unavailable | The risk policy or the plan data has an error. Plan still works |
| `Plan failed: terraform hit an error, so changes may be missing.`, above any changes by level | The plan loaded with `-plan` failed, so it holds only part of the changes. They keep their levels, with no overall level |
| Terraform's error | `terraform plan` failed |

A level of `none` means that the policy says so. It does not promise that the change is safe. A change marked `(phantom)` still gets a level.

**While Risk loads**, `Esc` cancels the request and leaves; a result that arrives later is ignored, so the next `R` asks again. `q` goes Home and lets a `terraform plan` that runs for Risk go on. If another plan finishes meanwhile, Risk shows the result for that one, even when tfui then unpins addresses it does not change.

**When you edit the policy or the configuration**, tfui notices the next time you open Risk or change the context, among [other moments](../reference/risk-policy-contract.md#reload-and-publication). It does not watch the files.

## How a level is decided

These are the rules of the **built-in policy**, used when you configure no other. A custom policy replaces them
completely: it owns every level and reason, with no fallback to these. Reads, no-ops, pure moves and imports, and
output-only changes are not assessed; a change that comes with a move or import is. The
[policy contract](../reference/risk-policy-contract.md) has the exact rules.

### Risk Levels

| Level | Meaning | Example |
|-------|---------|---------|
| **Critical** | Deleting or replacing a critical or high-risk resource | Deleting an RDS instance, replacing a KMS key, deleting a VPC |
| **High** | Updating a critical or high-risk resource, or deleting a medium-risk one | Modifying IAM roles or a VPC, deleting a security group |
| **Medium** | Updating a medium-risk resource, creating a critical or high-risk one, or deleting an unlisted one | Updating security groups, modifying Route53 records, creating an IAM role |
| **Low** | Creating a medium-risk or unlisted resource, or updating an unlisted one | Creating an SNS topic, updating an `aws_instance` |
| **None** | The policy says the change carries no risk | Only a custom policy returns `none`; the built-in rules below never do |

### Classification Rules

**Delete / Replace actions:**

- Critical-type resource → **Critical**
- High-risk resource → **Critical**
- Medium-risk resource → **High**
- Everything else → **Medium**

**Update actions:**

- Critical-type resource → **High**
- High-risk resource → **High**
- Medium-risk resource → **Medium**
- Everything else → **Low**

**Create actions:**

- Critical/high-risk resource → **Medium**
- Everything else → **Low**

**No-op and read:** Not assessed.

### Resource Type Categories

These are every type in each category; the production policy source is `internal/riskpolicy/builtin.rego`.

**Critical (data-bearing / encryption):**

- AWS: `aws_db_instance`, `aws_rds_cluster`, `aws_rds_cluster_instance`, `aws_dynamodb_table`, `aws_s3_bucket`,
  `aws_efs_file_system`, `aws_fsx_lustre_file_system`, `aws_fsx_windows_file_system`, `aws_redshift_cluster`,
  `aws_elasticache_cluster`, `aws_elasticache_replication_group`, `aws_docdb_cluster`, `aws_neptune_cluster`,
  `aws_kms_key`, `aws_kms_alias`
- GCP: `google_sql_database_instance`, `google_storage_bucket`, `google_kms_key_ring`, `google_kms_crypto_key`
- Azure: `azurerm_sql_server`, `azurerm_cosmosdb_account`, `azurerm_storage_account`, `azurerm_key_vault`

**High (access / networking / compute):**

- AWS: `aws_iam_role`, `aws_iam_policy`, `aws_iam_user`, `aws_iam_group`, `aws_iam_instance_profile`, `aws_vpc`,
  `aws_subnet`, `aws_route_table`, `aws_nat_gateway`, `aws_internet_gateway`, `aws_eip`, `aws_lb`, `aws_alb`,
  `aws_elb`, `aws_ecs_cluster`, `aws_eks_cluster`, `aws_lambda_function`, `aws_cloudfront_distribution`
- GCP: `google_compute_network`, `google_compute_subnetwork`, `google_container_cluster`, `google_project_iam_member`
- Azure: `azurerm_virtual_network`, `azurerm_kubernetes_cluster`, `azurerm_role_assignment`

**Medium (security rules / DNS / messaging):**

- AWS: `aws_security_group`, `aws_security_group_rule`, `aws_network_acl`, `aws_route53_record`,
  `aws_cloudwatch_log_group`, `aws_sns_topic`, `aws_sqs_queue`, `aws_ecr_repository`
- GCP: `google_compute_firewall`, `google_dns_record_set`
- Azure: `azurerm_network_security_group`, `azurerm_dns_zone`

### Lambda updates

Every update of `aws_lambda_function` is **high**, and the reason says what the plan shows about the code:

- **The code source changes:** `filename`, `s3_bucket`, `s3_key`, `s3_object_version`, `image_uri` or `source_code_hash` has a new value. The plan does not show whether the deployed code differs.
- **The code source is unknown or sensitive:** the reason says that tfui cannot tell whether the code is the same.
- **Only other attributes change:** the reason names a configuration change, which does not mean that code is uploaded.
- **None of these applies:** the reason names the action and the resource type.

The first that applies wins. A hash that stays the same, null or absent is no code change; an unknown hash counts as unknown.

The [authoring guide](../guides/risk-policy-authoring.md) has a complete custom Lambda example with tests.

### Colors

Every view that shows a level uses the same colors:

- Critical — bold magenta
- High — bold red
- Medium — amber
- Low — green

The overall level of a complete, nonempty assessment is its highest one. Plan's badges and [Blast Radius](blastradius.md)
use the same assessment; Blast Radius combines it with counts and destructive actions into its own impact score.

### Limits

The levels are rules of thumb, not a guarantee that a change is safe. When plan data is missing or invalid, or the policy fails, tfui shows risk as unavailable, never as `none`. When only part of the plan could be assessed, there is no overall level and `tfui risk` fails. It also fails on a loaded plan that failed, whatever the threshold.

For the exact difference between these states, see the [policy contract](../reference/risk-policy-contract.md#assessment-aggregation-and-user-facing-states).

## On the command line

```bash
tfui risk -ci -plan ./plan.json
tfui risk -ci -plan ./plan.json -json -risk-threshold high
terraform show -json tfplan.out | tfui risk -ci -plan -
```

`-plan` takes the JSON of `terraform show -json`, from a file or stdin, and then needs no terraform binary. Without it, tfui runs `terraform plan`. The JSON is only analyzed: terraform cannot apply it.

`-json` prints tfui's risk report. `tfui plan -json` prints terraform's own JSON, without risk.

For the flags, see the [CLI reference](../reference/cli-reference.md#tfui-risk); for the report's format and how the
threshold compares, the [policy contract](../reference/risk-policy-contract.md#command-threshold-and-report-v1); for the
output streams and exit codes, the [I/O contract](../reference/cli-io-contract.md#risk-command-v1).

## Configuration

Without `risk_policy`, tfui uses the built-in policy. Set it to the path of your own policy, which must be complete. The
[policy contract](../reference/risk-policy-contract.md#source-selection) says which setting wins between the root, a
member and a workspace, what a path is relative to, and how to go back to the built-in policy.

```hcl
# Project tfui.hcl
defaults {
  risk_policy = "policies/team"
  plugin "risk" {
    threshold = "high"
  }
}
```

`threshold` makes `tfui risk` fail when the highest level reaches it, and is `off` by default. `-risk-threshold` overrides it. The
[policy contract](../reference/risk-policy-contract.md#command-threshold-and-report-v1) lists the accepted values.
An invalid `threshold` [stops tfui at start](../guides/configuration.md#what-stops-tfui), and so does a `level` setting,
whose error names `threshold`.

Set `plugin "risk"` in the root `tfui.hcl` only; a member's file cannot have it. Turning Risk off with `enabled` leaves
the risk badges in Plan, which use the same policy. See [configuration](../guides/configuration.md) for turning plugins
off, and the [authoring guide](../guides/risk-policy-authoring.md) for complete policies to copy and their tests.

## Related

- [Plan](plan.md) — review the plan tree and shared risk badges
- [Blast Radius](blastradius.md) — module-level impact, from the same levels
- [Phantom Changes](phantom.md) — updates whose values are equal after normalization
