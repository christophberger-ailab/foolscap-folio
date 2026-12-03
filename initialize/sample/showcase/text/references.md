---
title: References
id: references
order: 2
review: "Check the wording"
---

# References

## Variables

This project is made with {{product}}, a value from the `vars` of `folio.yml`. The long form says the same: {{< var product >}}.

## Cross-references {#xref}

A link to a heading by its key fills in its name, and in the numbered handout its number: [](#xref). It can show the name alone, [](#xref){.name}, point to a heading on another page, [](#diagrams:flow), or keep a link text of its own: [the variables](#variables).

A figure's key starts with `fig-`, so it never clashes with a heading's: [](#fig-the-logo-two-centimeters-high) names the logo on the page about image sizes.

## Definition lists

Callout
: A box that draws attention to a note, a tip or a warning.

Span
: A bracketed piece of text with attributes, `[text]{.class}`.

{{< pagebreak >}}

## Comments

<!-- An HTML comment like this one is in no output. -->

The comment above this line is in no output.
