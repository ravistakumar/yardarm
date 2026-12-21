# Releasing yardarm

For the maintainer. No release has been made yet; this is the procedure for the first one and the
ones after it. Only the maintainer tags: no agent, script or workflow creates a tag.

yardarm is a Go library, so a release is a tag `vX.Y.Z` on a commit of `main`. The tag is what
`go get github.com/ravistakumar/yardarm@vX.Y.Z` fetches; there are no archives or binaries. Pushing
the tag starts [.github/workflows/release.yml](../.github/workflows/release.yml), which:

1. runs the CI checks again on Linux and macOS (`make check`, `make demo-check` and
   `scripts/links.sh`, with go.mod tidy and free of requirements);
2. refuses a tag whose commit is not on `main`, a tag that is not `vX.Y.Z[-suffix]`, and a tag with
   no section in `CHANGELOG.md`;
3. creates a **draft** release whose notes are the tag's `CHANGELOG.md` section.

The workflow never publishes the draft, never pushes, never tags and never marks a release as
latest. The draft is only the notes, though: once the tag is public, the Go module proxy can
fetch it at any time, and anyone's `go get` makes it do so. **Check everything before you push the
tag.**

Versions follow [Semantic Versioning](https://semver.org/): `vX.Y.Z`, or `vX.Y.Z-suffix` (for
example `v0.1.0-rc.1`) for a pre-release, which the workflow marks as one. `go get ...@latest`
prefers a release, but while the module has no release it chooses the newest pre-release.

## Where the version comes from

There is no version string in the kit to update: a program that uses yardarm records the version in
its own `go.mod`. The example's `cfgcheck version` prints the version in Go's build information,
which `go install github.com/ravistakumar/yardarm/examples/cfgcheck@vX.Y.Z` sets to the tag.

## A trial run

Before the first release, and whenever the release workflow has changed, try it with a pre-release
tag, which needs no changelog commit:

```sh
git switch main && git pull --ff-only     # main, green in CI
git tag -a v0.1.0-rc.1 -m "yardarm v0.1.0-rc.1 (trial)"
git push origin v0.1.0-rc.1
```

A pre-release tag whose version has no heading of its own in `CHANGELOG.md` takes the
`## [Unreleased]` section as its notes, and that section must not be empty. Check the draft as in
step 6 below, then delete the draft (Releases, the draft, "Delete"). You may delete the tag too:

```sh
git push origin :refs/tags/v0.1.0-rc.1
git tag -d v0.1.0-rc.1
```

The module proxy may keep the version even so, and until v0.1.0 exists a plain `go get` may choose
it. So run the trial only on a commit you would let people use, and release v0.1.0 soon after.
Never reuse a pre-release tag once it has been pushed; if the trial fails, fix it and try `-rc.2`.

## Steps

1. **Check that `main` is green** in CI on macOS and Linux, and that your checkout is `main` at the
   commit CI tested: `git switch main && git pull --ff-only`.
2. **Write the release notes.** In `CHANGELOG.md`, add a heading for the version (without the `v`)
   and today's date under `## [Unreleased]`, and move the entries under it:

   ```markdown
   ## [Unreleased]

   ## [0.1.0] - 2027-01-15

   ### Added
   ...
   ```

   Keep `## [Unreleased]`, empty, for what comes next. The draft's notes are everything between
   `## [0.1.0] ...` and the next `## ` heading, published as written, so read the section as a
   stranger would. In the same commit, bring the pages that speak of the release up to date: the
   status note and the Status section of `README.md`, "Where things stand" in `AGENTS.md`, and
   `metadata.version` in the two skills.
3. **Get that commit onto `main`.** If `main` is protected, through a pull request:

   ```sh
   git switch -c changelog-0.1.0
   git commit -am "changelog: 0.1.0"
   git push -u origin changelog-0.1.0    # open the pull request; merge it once CI is green
   ```

4. **Tag the commit on `main`, once CI is green on it, and push the tag:**

   ```sh
   git switch main && git pull --ff-only
   git log -1 --oneline                  # the changelog commit, or its merge
   git tag -a v0.1.0 -m "yardarm v0.1.0"
   git push origin v0.1.0
   ```

5. **Wait for the Release workflow** (the Actions tab). Each check stops with an error that says what
   is wrong.
6. **Check the draft** (Releases, "Draft"): its title is the tag, its notes are the `CHANGELOG.md`
   section, and it has no files beyond the source archives GitHub adds to every release.
7. **Publish** the draft. Whether it is "latest" is your choice when you publish.
8. **Check that the module resolves**, from a folder outside the checkout:
   `GOTOOLCHAIN=local go list -m github.com/ravistakumar/yardarm@v0.1.0`. This also asks the module
   proxy to fetch the version, after which pkg.go.dev can show its documentation.

## When something is wrong after the tag is pushed

A pushed tag of a Go module cannot be taken back: the module proxy and the checksum database may
already have recorded it, and they keep it for good. Never move or reuse a published tag. Instead:

- delete the draft release if it is not published yet;
- fix the problem on `main` and release a new version;
- if the bad version must not be used, add a `retract` directive for it to `go.mod` in that new
  version, with a comment that says why, so that `go get` and `go list -m -u` warn about it.
