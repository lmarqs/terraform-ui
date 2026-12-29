---
layout: default
title: Write a Custom Terraform Risk Policy in Rego
seo:
  description: "Write your own terraform risk rules in Rego: copy a working policy, change a level, test it and select it in tfui.hcl."
description: "Shows how to copy, change, test and select a risk policy of your own."
audience: "Users who want other risk levels than the built-in ones. Know terraform; have never used Rego"
---

# Author a risk policy

A risk policy gives each planned change a level and a reason. It is written in Rego, the language of
[Open Policy Agent](https://www.openpolicyagent.org/docs/policy-language) (OPA). Start from the
[example](https://github.com/lmarqs/terraform-ui/tree/main/examples/risk-policy/lambda), which rates AWS Lambda
functions and layers, and gives every other change the level `low`.

You need tfui, and [OPA](https://www.openpolicyagent.org/docs#1-download-opa) for the tests.

## 1. Copy the example

```sh
git clone --depth 1 https://github.com/lmarqs/terraform-ui.git /tmp/terraform-ui
mkdir -p policies
cp -R /tmp/terraform-ui/examples/risk-policy/lambda policies/team
opa test policies/team
```

`main.rego` holds the rules, `main_test.rego` the tests, and `fixtures.json` the changes that the tests use.

## 2. Change a level

Your policy replaces the built-in one, so deleting a database is now `low` too. Add a rule at the end of `main.rego`:

```rego
classification := {
    "level": "critical",
    "reasons": [{
        "code": "database-delete",
        "message": "Deletes or replaces a database.",
        "paths": [],
    }],
} if {
    input.resource.type == "aws_db_instance"
    destructive
}
```

The lines after `if` must all be true for the rule to apply. `destructive` is a rule in the same file: the change
deletes or replaces the resource.

`opa test policies/team` now fails at `test_database_delete`. In `main_test.rego`, change what that test expects to
`"critical"` and `"database-delete"`, and run it again.

## 3. Select the policy

```hcl
# tfui.hcl
defaults {
  risk_policy = "policies/team"
}
```

## 4. Run it on a real plan

```sh
terraform plan -out tfplan.out
terraform show -json tfplan.out | tfui risk -ci -plan -
```

The report shows each change with its level and your reason. `risk unavailable: compilation_failed` although the tests
pass means that the policy uses a function that OPA has and tfui [does not allow](../reference/risk-policy-contract.md#what-rego-can-use).

The [policy contract](../reference/risk-policy-contract.md) lists everything a rule can read and return.
