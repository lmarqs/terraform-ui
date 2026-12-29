---
layout: default
title: "Browse Terraform Outputs and Their JSON"
key: o
category: navigation
default_enabled: true
seo:
  description: "View the terraform output values of the current workspace in a list filterable by name, with sensitive values hidden."
description: "Describes how Outputs shows the output values of the current workspace, and how a script reads them."
audience: "Users who need an output value of the current workspace, such as an endpoint or an ID"
---

# Outputs

Press `o` on Home to read the output values of the current workspace, or run `tfui output -ci` in a script. Both hide
sensitive values; `-json` includes them.

![Outputs]({{ site.baseurl }}/assets/demo/output.gif)

## In tfui

Each row has the output's name, its type and its value. Press `/` to filter by name, and `Ctrl+r` to load the values
again. The other [keys](../reference/keys.md) work as in every view.

| Value | How it shows |
|---|---|
| String | Without quotes; a text of several lines takes several rows |
| List, map or object | As JSON on one line. `Ctrl+w` wraps it |
| Sensitive value | `(sensitive)` |

## On the command line

```bash
tfui output -ci                                 # one "name = value" for each output
tfui output -ci -json | jq -r .endpoint.value   # the value of the output "endpoint"
```

`-json` prints the JSON of `terraform output -json`, **sensitive values included**.
