# Comparison

{{comparison_manifest}}

# Background and provenance

{{background_context}}

# Visible change inventory and role scope

{{change_inventory}}

# Available captured context

{{context_index}}

# Task

Explain the demonstrated problem, mechanism, before/after behavior, affected workflows, compatibility consequences, and verification limits for this comparison. Treat stated intent as a claim until supported. Inspect the complete visible change inventory before deciding the scope. Follow important effects beyond changed files.

Use the investigation protocol, but skip inapplicable paths. Preserve the difference between a required fix, the consequences of the chosen implementation, incidental changes, and pre-existing behavior. Resolve questions answerable from the available code instead of handing them back as generic maintainer decisions.

Write a concise maintainer brief: conclusion first, each material effect once, with its compatibility cost, decisive conditions and nearby citations. A short paragraph can be enough. Keep distinct affected workflows and independent risks, not an inventory of implementation details. Use a before/after table when comparing outcomes of the same operation across inputs, modes or states is clearer than prose. State meaningful verification limits once.

Use ### for sections and #### for subsections when needed, not standalone bold text. End with supported recommendations under a localized `### Pre-merge maintainer decisions`: a required fix, an acceptance check with an observable pass condition, or a genuine choice. Omit the section if none applies.
