---
layout: default
title: "Terraform Force Unlock for Stale State Locks"
key: "—"
category: utility
default_enabled: true
seo:
  description: "Remove a stale Terraform state lock: press u on a lock error in tfui, or run tfui force-unlock with the lock ID."
description: "Describes how to remove a state lock that a finished run left behind."
audience: "Users whose plan or state is blocked by a lock"
---

# Force Unlock

Remove a state lock that a run left behind.

**Check first that nobody is running terraform on this state.** The lock keeps two runs from writing the state at the
same time. The lock error says who took the lock and when.

![Force Unlock]({{ site.baseurl }}/assets/demo/forceunlock.gif)

## In tfui

Press `u` on the lock error in State or Plan. tfui asks whether to remove that lock, and `y` removes it. `Esc` then goes
back to where you started.

To remove a lock that tfui has not run into, type `:forceunlock` and enter its ID.

## On the command line

Terraform's lock error shows the ID.

```bash
tfui force-unlock <lock-id>          # terraform asks; only "yes" removes the lock
tfui force-unlock -force <lock-id>   # removes the lock without asking
```

Terraform reads the answer from stdin. A script or CI job uses `-force`: with nothing to read, terraform keeps the lock
and exits 1.
