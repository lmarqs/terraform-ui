---
layout: default
title: "Terraform UI Features: Plan Review, State Browser, Risk"
nav_order: 3
has_children: true
seo:
  description: "Features of tfui, a terminal UI for Terraform, OpenTofu and Terragrunt: review a plan by risk, apply it, browse state and outputs, and switch workspaces."
description: "Lists every feature with the key that opens it, and how to turn one off."
audience: "Users looking for the screen that does a task, or turning one off"
---

# Terraform UI features

terraform-ui (`tfui`) is a terminal UI for Terraform, OpenTofu and Terragrunt. Use it to review a plan by risk, apply it,
browse and edit state, read outputs and switch workspaces. Most screens open with one key from Home, and each card says
how to open its screen.
{%- assign features = site.data.nav | where: "section", "Features" | first %}
{%- assign open = false %}
{% for f in features.pages %}{% if f.group %}{% if open %}</div>
{% assign open = false %}{% endif %}{% if f.summary %}
## {{ f.group }}

<div class="cards">
{% assign open = true %}{% endif %}{% endif %}{% if f.summary %}{% assign target = site.pages | where: "path", f.path | first %}<a class="card link-card" href="{{ target.url | relative_url }}">{% include icons/{{ f.icon }}.svg %}<strong>{{ f.title }}</strong><kbd>{{ f.opens | default: target.key }}</kbd><span>{{ f.summary }}</span></a>
{% endif %}{% endfor %}{% if open %}</div>{% endif %}

## More

- [AI coding agents](ai-agents.md): the headless output agents and CI get, with no flag to set
- [Compare Terraform TUIs](comparison.md): tfui beside TFTUI, Terraprism and SayYoungMan/tfui, and when to choose each

## Turn a feature off

Every feature is on by default. To turn one off, add a `plugin` block with its ID under `defaults` in the project's root
`tfui.hcl`:

```hcl
defaults {
  plugin "phantom" {
    enabled = false
  }
  plugin "blastradius" {
    enabled = false
  }
}
```

| Feature | ID |
|---|---|
{% for f in features.pages %}{% if f.summary %}{% assign target = site.pages | where: "path", f.path | first %}| {{ f.title }} | `{{ target.id }}` |
{% endif %}{% endfor %}
[Plan review](../plugins/plan.md#configuration) and [Risk analysis](../plugins/risk.md#configuration) have settings of their own.
