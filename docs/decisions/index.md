---
layout: default
title: Decisions
seo:
  description: The decision records behind tfui, and the reasoning behind each one
description: "Lists the decision records of tfui and says what a record is."
audience: "Contributors and agents about to change a design and checking what was decided"
---

# Decisions

A record states one choice that shaped tfui: what we decided, why, what it costs, and what we rejected. It holds also where
the code does not follow yet, and then it links the issue.

{% assign records = site.pages | where_exp: "p", "p.path contains 'decisions/'" | sort: "title" %}
{%- for record in records %}{% unless record.path == page.path %}
- [{{ record.title }}]({{ record.url | relative_url }})
{%- endunless %}{% endfor %}

The other decisions are still in [the numbered records](../adr/index.md).
