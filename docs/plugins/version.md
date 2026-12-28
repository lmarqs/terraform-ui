---
layout: default
parent: Features
title: "tfui Version, Terraform Version and Providers"
id: version
key: "—"
category: utility
default_enabled: true
seo:
  description: "Show the tfui version and platform, the resolved terraform binary version and its provider selections, to confirm which terraform is in use."
description: "Describes what Version shows: tfui version, platform and provider selections."
audience: "Users filing a bug report, or checking which terraform binary tfui runs"
---

# Version

See which tfui and which terraform you are running, with the platform and the provider selections.

![Version]({{ site.baseurl }}/assets/demo/version.gif)

## What you can do

| To | In tfui | On the command line |
|---|---|---|
| Show version info | `:version` in command mode | `tfui version` |
| Get version as JSON | — | `tfui version -json` |

## In tfui

Type `:version` in command mode. `Esc` returns to where you were, and `q` goes Home.

### Keys

| Key | Action | When |
|-----|--------|------|
| `Esc` | Back to the previous view | Always |
| `q` | Back to Home | Always |

## On the command line

```bash
tfui version          # Text output
tfui version -json    # Structured JSON
```

Exit codes: see [CLI I/O contract](../reference/cli-io-contract.md#exit-codes).

## Related

- [CLI Reference](../reference/cli-reference.md) — full command documentation
