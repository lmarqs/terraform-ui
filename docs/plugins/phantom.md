---
layout: default
title: "Terraform Phantom Changes: Null Against Absent"
key: P
seo:
  description: "What the (phantom) mark on a Terraform plan update means: its values differ only in null against an absent field. Which updates get it, and where it shows."
description: "Describes which updates tfui marks as phantom, and where the mark shows."
audience: "Reviewers of a noisy plan who ask what the (phantom) mark on an update means"
category: analysis
default_enabled: true
---

# Phantom Changes

`(phantom)` marks an update whose old and new values differ only in fields that are null on one side and absent on the
other. Terraform still plans the update, and an apply still runs it.

![Phantom Changes]({{ site.baseurl }}/assets/demo/phantom.gif)

## What counts as phantom

Every attribute that the update changes must differ only in null against an absent field, at any depth:

| Old value | New value | Phantom |
|---|---|---|
| `{"team": "web", "note": null}` | `{"team": "web"}` | Yes |
| `[{"port": 80, "note": null}]` | `[{"port": 80}]` | Yes |
| `["rm", "x"]` | `["x", "rm"]` | No: the order of a list can matter |
| `"{\"a\":1,\"b\":2}"` | `"{\"b\":2,\"a\":1}"` | No: tfui does not look inside JSON strings |

Creates, deletes and replaces are never phantom.

## Where the mark shows

- [Plan](plan.md) and [Blast Radius](blastradius.md) show `(phantom)` on the change. Its details in Plan say
  `Phantom:  yes (only null against an absent field)`.
- The Phantom Changes view lists only the phantom changes. Press `P` on Home or over
  [another view](../reference/keys.md#risk-phantom-changes-and-blast-radius). It uses the plan you reviewed; without
  one, it runs `terraform plan`. `Enter` shows a change's old and new values.

The mark changes no count: a phantom change keeps its [risk level](risk.md) and counts in the summary and the exit code.

## On the command line

Phantom Changes has no command. The text output of `tfui plan` puts the mark after the address:

```text
~ aws_iam_role.app
~ aws_s3_bucket.logs (phantom)

Plan: 0 to add, 2 to change, 0 to destroy.
```

A script that reads addresses from this output strips a trailing ` (phantom)`, and only that: the key in an address can
hold spaces. `tfui plan -json` prints terraform's own document, without the mark.
