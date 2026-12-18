# Design

## Body layout

The proposal follows the identity marker with no wrapper, between two HTML comments
(`<!-- specsync:section=proposal -->` and `<!-- specsync:end=proposal -->`). Original ask, Design
notes and Discoveries stay folded: they are history, not the brief. `pull` still reads the folded
proposal that earlier versions wrote.

## Edit detection

The ref cache stores `body_hash`: SHA-256 of the body specsync last wrote, after normalising line
endings, dropping the identity marker and neutralising checkbox state (checkbox edits are merged
by reconcile, not treated as text edits). Before a push to an existing issue, sync reads the body
and compares. A different hash means someone edited it: the change is skipped with a note naming
`specsync pull -issue N`; `-force` overwrites anyway. No stored hash (older cache, first sync)
means no check. `pull` stores the hash of the body it read, so the next sync proceeds.

## References

A backticked slug that matches another change with a ref in the same provider is rendered
`[`slug`](issue-url)<!-- specsync:ref -->`; pull turns marked links back into the bare slug.
`owner/repo #N` (also `owner/repo:#N`) is written `owner/repo#N`. Code fences and inline code
other than the slug itself are left alone.
