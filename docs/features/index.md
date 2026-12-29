---
layout: default
title: "Terraform UI Features: Plan Review, State Browser, Risk"
nav_order: 3
has_children: true
seo:
  description: "Features of tfui, a terminal UI for Terraform, OpenTofu and Terragrunt: review a plan by risk, apply it, browse state and outputs, and switch workspaces."
description: "Lists every feature with the key that opens it."
audience: "Users looking for the screen that does a task"
---

# Terraform UI features

Find the screen for your task. The key on a card opens that screen from Home, unless the card says otherwise.
{%- assign features = site.data.nav | where: "section", "Features" | first %}
{%- assign open = false %}
{% for f in features.pages %}{% if f.group %}{% if open %}</div>
{% assign open = false %}{% endif %}{% if f.summary %}
## {{ f.group }}

<div class="cards">
{% assign open = true %}{% endif %}{% endif %}{% if f.summary %}{% assign target = site.pages | where: "path", f.path | first %}<a class="card link-card" href="{{ target.url | relative_url }}">{% include icons/{{ f.icon }}.svg %}<strong>{{ f.title }}</strong><kbd>{{ f.opens | default: target.key }}</kbd><span>{{ f.summary }}</span></a>
{% endif %}{% endfor %}{% if open %}</div>{% endif %}

## More

- [Keys](../reference/keys.md): the keys that work the same on every screen
- [AI coding agents](ai-agents.md): what an agent gets when it runs tfui
- [Exit codes](../reference/cli-io-contract.md#exit-codes): what a script can branch on
- [Version](../reference/cli-reference.md#tfui-version): the tfui and terraform in use, with `:version`
- [Compare Terraform TUIs](comparison.md): tfui beside TFTUI, Terraprism and SayYoungMan/tfui
- [Turn a feature off](../guides/configuration.md#turn-a-feature-off): in `tfui.hcl`
