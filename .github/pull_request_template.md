## What and why

<!-- What this changes and the problem it solves. Link the issue if there is one. -->

## How it was checked

<!-- For code: the test that fails without this change.
     For a message: the line a tool printed before and after, copied from real runs. -->

## Checklist

- [ ] `make check` passes.
- [ ] For a change to a code, its templates or the page and skill generators: `make gen` was run, and the
      generated files are in this pull request.
- [ ] No code was renamed, removed or given a new meaning. A published code ID keeps its meaning for good; a
      new meaning gets a new ID.
- [ ] For a change to the text form, the JSON form or an exit status: `docs/format.md` says the same, and every
      output pasted in the docs comes from a real run.
- [ ] For a change to yardtest: a fake tool that breaks the rule is reported by the check, and the good fake still
      passes.
- [ ] No new module in the root module: standard library only, and no `go.sum`.
- [ ] Docs and `CHANGELOG.md` say what changed.
- [ ] A person has read and run everything here. Commits have subjects like `area: lower-case sentence` and carry
      no assistant attribution lines.
