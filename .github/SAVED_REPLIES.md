# Saved replies

Reply templates for maintainers. GitHub saved replies are per user, so the shared copy lives here: paste, fill the
`<...>` parts, and keep them short and kind. Rules behind them are in [CONTRIBUTING.md](../CONTRIBUTING.md).

## Welcome

Thanks for the pull request. To merge it we need: one linked issue marked `status: ready`, the Intention and How this
was found sections in your own words, a test that fails before and passes after, and, for a performance claim, the
before and after numbers measured as docs/benchmarks/methodology.md describes. CI runs on the pull request. We reply
within a few days.

## Needs proof

Not mergeable yet: the claim is not proven. Missing: <test that fails before | identical-output check | at least 10
runs on both sides | peers | peak memory>. Without these the pull request is closed after 14 days of silence; reopen it
when the proof is attached.

## Needs an issue first

Please open an issue first (template: Performance claim, bug or feature). One pull request closes exactly one issue,
and a maintainer marks it `status: ready` before review. Link it with `Closes #N` and we continue here. Typo and
docs-only fixes are exempt.

## Duplicate, merged into another issue

This overlaps with #<N>, which now tracks it. Closing as a duplicate to keep one thread; your findings are copied
there with credit. Please continue in #<N> and point your pull request at it.

## Declined, with the reason

Thanks for the work. Declining because <output changes | memory goes up | the gain is within noise (p=<value>) | it is
outside the scope of #<N> | it conflicts with <document>>. Evidence: <link or number>. This is no judgement of the
effort; a changed proof reopens it.

## Protected area

This change touches <area>, which changes only through an accepted issue that names it. Please open one (or extend
#<N>) and say why the change is needed; we continue here once it is `status: ready`.

## AI disclosure

The Intention and How this was found text reads as AI-written. Those sections must be yours, as CONTRIBUTING says.
Rewrite them and tick the AI box honestly, or we close the pull request. No penalty the first time.

## Merged, thank you

Merged in <sha>. Thanks <name>: <one concrete thing that was good, for example the notes on how it was found>. Issue
#<N> closes, and the changelog fragment lands in the next release.

## Closed for silence

Closing after 14 days without the proof we asked for. Nothing is lost: reopen it when the proof is attached.
