---
name: tfui-tui-ux
description: "Which docs section covers which part of tfui's interface: layout, keys, hints, pins, confirmations, loading, errors. Use before editing plugins/, internal/ui/ or pkg/sdk/frames/, or any View(), Hints() or key handling."
---

# TUI UX: where to look

Read `docs/decisions/thin-interface-over-terraform.md` first, then the row your change touches.

| Change | Read |
|--------|------|
| Layout, tree, scroll gutter, colors | `docs/reference/tui-ux.md`: Layout, Visual patterns, Colors |
| A new view | `docs/reference/tui-ux.md`: Data and action plugins |
| A key | `docs/reference/tui-ux.md`: Key layers, Assigned and free keys |
| A hint or an actions bar | `docs/reference/tui-ux.md`: Where a hint goes |
| Pins, filters, what a key does for the user | `docs/reference/keys.md` |
| Loading, streaming, cancelling, errors | `docs/development/view-contract.md`: State lifecycle, Loading, Errors |
| A question before an action | `docs/development/view-contract.md`: Questions |
| Scrolling, render speed | `docs/development/view-contract.md`: Scrollable content, Performance |
| Moving between views | `docs/development/architecture.md`: Navigation |
