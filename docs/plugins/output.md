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

Press `o` on Home to read the output values of the current workspace. In a script, run `tfui output -raw <name>` for one
value or `tfui output -ci` for all of them. The view and `-ci` hide sensitive values; a name or `-json` shows them.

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
tfui output -raw endpoint    # the value of the output "endpoint", as plain text
tfui output -json subnets    # the value of the output "subnets", as JSON
tfui output -ci              # one "name = value" for each output
tfui output -ci -json        # every output, as JSON
```

With a name, tfui opens no screen, and the answer and the exit code are those of `terraform output`. `-raw` takes a
string, a number or a boolean; use `-json` for a list, a map or an object.

A name that does not exist is an error. In a state without any output, terraform only warns, on stdout and with exit
code 0; with `-json` it is an error there too.

A name and `-json` print **sensitive values too**, as terraform does.
