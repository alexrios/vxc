## Summary

What changes and why.

## Evidence

Before and after, with the commands you ran. Say what you did not verify.

## Checklist

- [ ] `mise run check` passes locally
- [ ] A fix ships the test that fails without it
- [ ] User-visible changes add a fragment under `changes/`
- [ ] Docs are updated where behaviour changed
- [ ] No secrets, personal paths or host names in the diff
- [ ] A change to a package of the `test/build` import closure, or to the link-argument code of `test/app`, that can change a compiled archive or a test binary bumps `build.Format` and records it in `test/build/testdata/format`
