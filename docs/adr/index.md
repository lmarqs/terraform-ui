---
title: Numbered decisions
seo:
  description: The architecture decision records behind tfui, and the reasoning behind each one.
description: "Lists the numbered decision records that have no successor in docs/decisions/ yet."
audience: "Contributors about to change a design and checking what was decided"
---

# Numbered decisions

These records are moving to [Decisions](../decisions/index.md), one group at a time; look there first. Every record has the same shape:

- The opening paragraphs state the decision, then the problem that forced it.
- `## Consequences` says what the decision costs and what it requires of code written under it.
- `## Considered Options` lists the alternatives weighed and why each lost.

{% assign adrs = site.pages | where_exp: "p", "p.path contains 'adr/0'" | sort: "path" %}
{% for adr in adrs %}
- [{{ adr.title }}]({{ adr.url | relative_url }})
{%- endfor %}
