---
layout: default
title: Risk policy contract
seo:
  description: "What a tfui risk policy in Rego receives for each planned terraform change, what it must return, which functions it can use, and every error code."
description: "Specifies what a risk policy receives and must return, how tfui finds it, and its error codes."
audience: "Policy authors who need an exact name, value or error code. Know terraform plans and basic Rego"
---

# Risk policy contract

A risk policy is a set of Rego rules that gives each planned change a level and a reason. tfui runs it once for each
change, passes that change as `input`, and reads the answer from `data.tfui.risk.v1.classification`.

To write your first policy, start with the [authoring guide](../guides/risk-policy-authoring.md). The JSON that
`tfui risk` prints is in the [I/O contract](cli-io-contract.md#risk-report).

## Which changes are assessed

A policy is asked about every **mutation**: the create, update, delete or replacement of one resource. This includes a
mutation that comes with a move or an import, and one that tfui marks as [phantom](../plugins/phantom.md).

It is not asked about the rest: reads, no-ops, forgets (`removed` blocks with `destroy = false`), output changes, and
moves and imports that change nothing else.

A policy must give a level to every mutation it is asked about. When one has none, that is
[an error](#error-codes), and tfui does not ask the built-in policy instead.

## Input

```json
{
  "schema_version": "tfui.risk.input/v1",
  "resource": {
    "address": "aws_lambda_function.worker",
    "previous_address": null,
    "deposed": null,
    "mode": "managed",
    "type": "aws_lambda_function",
    "name": "worker",
    "provider_name": "registry.terraform.io/hashicorp/aws",
    "index": {"kind": "absent"}
  },
  "change": {
    "actions": ["update"],
    "importing": null,
    "replace_paths": [],
    "before": {"kind": "object", "entries": {
      "memory_size": {"kind": "number", "value": "128"},
      "source_code_hash": {"kind": "null"},
      "environment": {"kind": "sensitive"}
    }},
    "after": {"kind": "object", "entries": {
      "memory_size": {"kind": "number", "value": "256"},
      "source_code_hash": {"kind": "unknown"},
      "environment": {"kind": "sensitive"}
    }}
  }
}
```

Every field is always present, and there are no others: a policy sees no other resource, no workspace and no
configuration.

| Field of `resource` | Value |
|---|---|
| `address`, `type`, `name`, `provider_name` | Strings, never empty |
| `previous_address` | The address before a move, or `null` |
| `deposed` | `null`, or the key of a deposed object, such as `"00000001"`: an old copy that terraform still has to delete. The new object has the same address |
| `mode` | `managed` or `data` |
| `index` | The `count` or `for_each` key, as a `number` or `string` [value](#values), or `{"kind": "absent"}` |

| Field of `change` | Value |
|---|---|
| `actions` | `["create"]`, `["update"]`, `["delete"]`, or for a replacement `["delete", "create"]` or `["create", "delete"]`, in the order terraform runs them |
| `importing` | `null`, or for an import `{"id": …, "unknown": …}`. With a known ID, `id` is `{"kind": "sensitive"}` and `unknown` is `false`; otherwise they are `{"kind": "unknown"}` and `true` |
| `replace_paths` | The attributes that force a replacement, as a list of paths of string keys and integer indexes. An empty path means the whole object |
| `before`, `after` | The resource's attributes, as [values](#values) |

### Values

`before`, `after` and everything in them are objects with a `kind`:

| Value in the plan | What the policy gets |
|---|---|
| String | `{"kind": "string", "value": "artifact.zip"}` |
| Boolean | `{"kind": "boolean", "value": false}` |
| Number | `{"kind": "number", "value": "128"}` |
| List | `{"kind": "array", "items": […]}`, in the plan's order |
| Object | `{"kind": "object", "entries": {…}}` |
| Null | `{"kind": "null"}` |
| Known only after apply | `{"kind": "unknown"}` |
| Sensitive | `{"kind": "sensitive"}` |
| Known only after apply, and sensitive | `{"kind": "sensitive_unknown"}` |
| No object: `before` of a create, `after` of a delete | `{"kind": "absent"}` |
| Attribute that is not in the plan | No key in `entries`, so the expression is undefined in Rego |

- **A number is a string**, spelled as in the plan. Compare numbers with `to_number`: as strings, `"1e3"` and
  `"1000"` differ.
- **A list or object that is unknown or sensitive as a whole** shows nothing of what is in it.
- **Only values that terraform marks as sensitive are hidden.** The report and the views print your messages as they
  are, so do not copy attribute values into them.

## Result

The package is `tfui.risk.v1` and the rule is `classification`. This is a complete policy:

```rego
package tfui.risk.v1

default classification := {
    "level": "low",
    "reasons": [{
        "code": "project-default",
        "message": "No rule of this project covers the change.",
        "paths": [],
    }],
}

classification := {
    "level": "critical",
    "reasons": [{
        "code": "database-delete",
        "message": "Deletes or replaces a database.",
        "paths": [],
    }],
} if {
    input.resource.type == "aws_db_instance"
    input.change.actions[_] == "delete"
}
```

The result has exactly these fields; any other is an error:

| Field | Value |
|---|---|
| `level` | `none`, `low`, `medium`, `high` or `critical` |
| `reasons` | 1 to 16 reasons, each with `code`, `message` and `paths` |
| `code` | Up to 64 lowercase letters, digits and `-`, starting with a letter |
| `message` | 1 to 512 characters, not only spaces, without line breaks, tabs or other control characters |
| `paths` | Up to 16 paths to the attributes that explain the level, such as `["after", "memory_size"]`, or `[]` |

A path starts with `before` or `after`, continues with string keys and list indexes from 0, and must lead to a value in
the input. It can end at an unknown or sensitive value, but not go below it.

If two rules match, they must return the same result. Different results are an error: tfui picks neither the highest nor
the first.

## What Rego can use

tfui contains OPA 1.19.1, the program that runs Rego. A policy can use:

- **Comparisons:** `==`, `!=`, `<`, `<=`, `>`, `>=`
- **Types:** `is_array`, `is_boolean`, `is_null`, `is_number`, `is_object`, `is_string`, `to_number`
- **Collections:** `count`, `object.get`, `object.keys`, `array.concat`
- **Strings:** `concat`, `contains`, `endswith`, `lower`, `sprintf`, `startswith`, `upper`

A policy that uses any other function does not compile, even in a rule that never runs. That includes `print`, `trace`,
arithmetic, set operators, string templates (`$"…"`) and `x in list` as a condition. Write `list[_] == x` instead;
`some x in list` and `every x in list` work.

A function that fails on its argument, such as `to_number("abc")`, ends the evaluation with an error. In `opa test`,
the expression is only undefined.

## Source selection

Name the policy with `risk_policy` in `tfui.hcl`:

```hcl
# tfui.hcl
member "services/api" {}

defaults {
  risk_policy = "policies/team"
}
```

```hcl
# services/api/tfui.hcl
risk_policy = "policies/api.rego"

workspace "dev-*" {
  risk_policy = ""
}
```

- **Which one applies:** the setting of the [matching workspace](../guides/configuration.md#workspace-matching), else
  the member's, else the one in `defaults`. It replaces the others whole. In a project without members, only `defaults`
  can hold it.
- **Without a setting, or with `""`,** the [built-in policy](../plugins/risk.md#how-a-level-is-decided) applies.
- **The value is a local path**, absolute or relative to the directory of the `tfui.hcl` that holds it. tfui takes it as
  written: no URL, variable or pattern.
- **A file** must end in `.rego`, but not in `_test.rego`.
- **For a directory,** tfui loads the `.rego` files directly in it, without `_test.rego` files. It ignores
  subdirectories and other files. `import` finds only what is in the loaded files.

tfui reads the policy again for every assessment. A `risk_policy` with an invalid value is an error, also when a member
or workspace replaces it.

## Error codes

An error reads `risk unavailable: <code>`. If only one change is affected, ` for <address>` follows. Plan and Apply
still work.

| Code | Cause |
|---|---|
| `configuration_invalid` | `risk_policy` is not a string, is only spaces, is a URL or is set twice; a `tfui.hcl` can no longer be read; or `-risk-threshold` has an unknown value |
| `source_unreadable` | The file or directory does not exist or cannot be read |
| `source_invalid` | The directory has no policy file, the file has the wrong name, or a file is empty |
| `source_changed` | A policy file or the setting changed while tfui assessed the plan. Run it again |
| `input_incomplete` | The plan lacks something a policy must get, or terraform deferred changes |
| `input_invalid` | The plan holds something tfui does not understand |
| `compilation_failed` | The policy has a Rego error or uses [a function it cannot](#what-rego-can-use) |
| `result_undefined` | The policy gives this change no result, or its package or rule has another name |
| `result_invalid` | The result breaks [a rule above](#result) |
| `result_cardinality` | The policy gives more than one result |
| `evaluation_conflict` | Two rules give different results |
| `evaluation_failed` | A function failed on its argument |

The first seven concern the whole plan: no change gets a level. The others concern one change, and the views still show
the levels of the rest.

## Versions

The names, values and meanings of `tfui.risk.input/v1` and `tfui.risk.v1` do not change. A change that would break a
policy gets a new version. A new tfui can bring a newer OPA, so run your tests again when you upgrade.
