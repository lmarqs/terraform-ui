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

Resource rows show the original action symbol, address, policy
explanation and compact attribute changes. Additional changes have an overflow count; inspect a resource for the
full diff and reasons. Unknown values keep their unknown notation and sensitive values stay masked.

Only resources are cursor items; group headings are skipped. The title shows the cursor/count, and a scroll
gutter appears when the list exceeds the viewport.

Open Risk after Plan to reuse the reviewed evidence without generating a second plan. Without a current plan,
tfui acquires one for Risk using the active Context's plan options, targeting the pins, like `:plan`, and cleans
up its temporary saved artifact.
Risk provides review and reporting; it adds no Apply action.

### Keys

| Key | Action | When |
|-----|--------|------|
| `j` / `k` / `↑` / `↓` | Move by one | Mutation list & inspection |
| `PgUp` / `PgDn` | Move by a page | Mutation list & inspection |
| `g` / `G` / `Home` / `End` | Jump to the first/last row | Mutation list & inspection |
| `←` / `→` | Scroll the list horizontally when wrapping is off | Mutation list |
| `Ctrl+w` | Toggle wrapping | Mutation list |
| `Enter` | Inspect the selected mutation's full diff and reasons | Mutation list |
| `←` / `→` | Scroll horizontally when wrapping is off | Inspection |
| `Ctrl+w` | Toggle wrapping | Inspection |
| `Ctrl+r` | Request the assessment again for the same plan | Plan failed or assessment unusable (not an invalid `-risk-threshold`, which a retry cannot change) |
| `Esc` | Close inspection; from the list, return to the view Risk was opened from, cancelling a request still loading | Inspection or list |
| `q` | Close inspection first; from the list, return Home (quit in standalone mode) | Inspection or list |

### Assessment states

While Risk loads, `Esc` cancels the request and leaves Risk. A result that arrives after it is ignored, so the next
`R` requests again. While the host runs `terraform plan` for Risk, `q` goes Home without cancelling it,
and any pins are cleared when that plan ends.

A complete nonempty assessment shows its maximum level and groups the classified mutations. An explicit
`none` is a policy classification, not a safety guarantee. With no eligible mutations, the view instead shows
`No eligible mutations (N changes not assessed).` Reads, no-ops and pure moves/imports are excluded; a phantom
label does not exclude a mutation.

Policy or input failure shows unavailable risk. A partial assessment retains classified resources and failed
rows for inspection, but supplies no overall classification. Plan review remains available on policy failure;
Terraform planning failures still report the Terraform error.

A plan that completes while Risk waits on a request made without it replaces that request with one for the
completed plan, so the view shows that plan's result instead of going idle, even when that plan also unpins
addresses it no longer changes.

Source and configuration are rechecked at assessment boundaries, including Risk activation and Context changes.
Edits are detected at the next boundary; there is no background watcher. See the
[source lifecycle](../reference/risk-policy-contract.md#reload-and-publication).

## How a level is decided

These are the rules of the **built-in policy**, used when you configure no other. A custom policy replaces them
completely: it owns every level and reason, with no fallback to these. Reads, no-ops, pure moves and imports, and
output-only changes are not assessed; a mutation that comes with a move or import is. The
[policy contract](../reference/risk-policy-contract.md) owns eligibility, validation and failure.

### Risk Levels

| Level | Meaning | Example |
|-------|---------|---------|
| **Critical** | Deleting or replacing a critical or high-risk resource | Deleting an RDS instance, replacing a KMS key, deleting a VPC |
| **High** | Updating a critical or high-risk resource, or deleting a medium-risk one | Modifying IAM roles or a VPC, deleting a security group |
| **Medium** | Updating a medium-risk resource, creating a critical or high-risk one, or deleting an unlisted one | Updating security groups, modifying Route53 records, creating an IAM role |
| **Low** | Creating a medium-risk or unlisted resource, or updating an unlisted one | Creating an SNS topic, updating an `aws_instance` |
| **None** | Explicit policy classification | A custom policy may explicitly return `none`; the built-in mutation rules below do not |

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

All updates of `aws_lambda_function` retain the built-in **high** classification. The explanation distinguishes
observed evidence without lowering configuration-only updates:

- Known changes to `filename`, `s3_bucket`, `s3_key`, `s3_object_version`, `image_uri` or `source_code_hash`
  identify changed code-source attributes, not deployed bytes or deployment ownership.
- Unknown or sensitive source evidence states that code equality cannot be established.
- Other observed attribute changes describe configuration evidence and do not establish a code upload.
- With no more specific evidence, the policy returns its explicit action/type explanation.

Known code-source changes take explanation precedence over uncertain source evidence, then configuration changes.
An unchanged hash, including a hash that stays null or absent, does not invent a source change; an unknown hash
remains uncertain.
The [authoring guide](../guides/risk-policy-authoring.md) provides a complete custom Lambda example and tests.

### Colors

Every view that shows a level uses the same colors:

- Critical — bold magenta
- High — bold red
- Medium — amber
- Low — green

The overall level of a complete, nonempty assessment is its highest one. Plan's badges and [Blast Radius](blastradius.md)
use the same assessment; Blast Radius combines it with counts and destructive actions into its own impact score.

### Limits

These classifications are heuristics, not a guarantee that a change is safe. A phantom label is advisory:
eligible phantom mutations are still assessed normally. Missing or invalid evidence, policy compilation failure
and invalid or missing classifications produce unavailable risk rather than `none`. Partial classifications
remain inspectable, but cannot produce an aggregate or a successful command report.

For exact distinctions among excluded changes, empty eligibility, explicit `none` and unavailable assessment,
see the [policy contract](../reference/risk-policy-contract.md#assessment-aggregation-and-user-facing-states).

## On the command line

```bash
tfui risk -ci -plan ./plan.json
tfui risk -ci -plan ./plan.json -json -risk-threshold high
terraform show -json tfplan.out | tfui risk -ci -plan -
```

`-plan` accepts Terraform show JSON from a file or stdin, so seeded analysis needs no Terraform binary.
Without it, tfui acquires a live plan for Risk. `-json` selects the versioned risk report; `tfui plan -json` continues to
emit Terraform JSON without risk fields. Show JSON is analysis input, not an executable saved plan.

The [CLI reference](../reference/cli-reference.md#tfui-risk) lists the command and flags. The
[policy contract](../reference/risk-policy-contract.md#command-threshold-and-report-v1) owns report schemas and
threshold comparison; the [I/O contract](../reference/cli-io-contract.md#risk-command-v1) owns channels and exits.

## Configuration

With no policy selector, Risk uses the embedded complete built-in policy. Select a local complete policy with
`risk_policy`; the [source selection contract](../reference/risk-policy-contract.md#source-selection) defines
root, Member and workspace precedence, declaration-relative paths and explicit reset to built-in.

```hcl
# Project tfui.hcl
defaults {
  risk_policy = "policies/team"
  plugin "risk" {
    threshold = "high"
  }
}
```

`threshold` controls command comparison and defaults to `off`; explicit `-risk-threshold` overrides it. Accepted
values and inclusive comparison are defined in the [threshold contract](../reference/risk-policy-contract.md#command-threshold-and-report-v1).
An invalid `threshold` [stops tfui at start](../guides/configuration.md#what-stops-tfui), and so does a `level` setting,
whose error names `threshold`.

Generic plugin settings such as `enabled` remain root-only; Member plugin blocks are rejected. Disabling the
Risk view does not disable the shared policy selector used by Plan. See [configuration](../guides/configuration.md)
for plugin enablement and the [authoring guide](../guides/risk-policy-authoring.md) for complete copyable policies
and isolated author tests.

## Related

- [Plan](plan.md) — review the plan tree and shared risk badges
- [Blast Radius](blastradius.md) — module-level impact from selected-policy classifications
- [Phantom Changes](phantom.md) — review advisory phantom labels
