---
name: tfui-tui-ux
description: "Which docs section covers which part of tfui's interface: layout, keys, hints, pins, confirmations, loading, errors. Use before editing plugins/, internal/ui/ or pkg/sdk/frames/, or any View(), Hints() or key handling."
---

# TUI UX: where to look

Read `docs/decisions/thin-interface-over-terraform.md` first, then the row your change touches.

| Change | Read |
|--------|------|
| Layout, tree, scroll gutter, colors | `docs/development/views.md`: Layout |
| A new view | `docs/development/views.md`: What a view returns |
| A key | `docs/development/views.md`: Key layers, Assigned and free keys |
| A hint or an actions bar | `docs/development/views.md`: Hints and keys |
| Pins, filters, what a key does for the user | `docs/reference/keys.md` |
| Loading, streaming, cancelling, errors | `docs/development/views.md`: Loading and errors |
| A question before an action | `docs/development/views.md`: Questions |
| Scrolling, render speed | `docs/development/views.md`: Lists and scrolling, Speed |
| Moving between views | `docs/development/architecture.md`: Navigation |
