# Changelog

Notable changes to yardarm are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). A release takes its notes from its section of this file
([docs/releasing.md](docs/releasing.md)).

## [Unreleased]

The first version, not released yet. yardarm is a Go library that gives a command-line tool or an
MCP server whose user is an agent its reporting layer. Standard library only in the root module;
Go 1.25 or later.

### Added

- **A 33 second film** of the whole flow at the top of a shorter README (`docs/film.gif`,
  `docs/film.mp4`); the details moved to pages in `docs/`.
- **The report** (package `yardarm`): one `Report` per run, finished by `Finish` or `Run` as text
  on stderr or as JSON on stdout, returning the exit status. Four statuses: 0 done, 1 refused,
  2 usage error, 3 could not tell. The status comes from the findings' kinds (a closed list of
  seven), so a limit, a missing service, a panic or an unclassified error never gives 1 or 2 by
  itself. `Report.AddError` adds every `Finding` an error holds, however `errors.Join` and `%w`
  wrapped it, and one could-not-tell finding for each part that holds none. A done report that
  cannot be written (a closed pipe, a full disk) gives 3, not 0.
- **Codes and findings:** a `Code` is declared once with finding and advice templates, the field
  that holds the literal to write, what it means, what to do, and an example. `Code.At` makes a
  finding at a place in a file or in the command line. `Catalog.Problems` checks a tool's codes.
- **The text form:** one line per finding, `WHERE: KIND: FINDING; ADVICE [CODE]`, at most 200
  bytes, with long values cut in the middle and marked, control characters and the characters that
  change the direction of text escaped in every part of a line, at most 20 finding lines, a cut line
  that says what was cut and where the whole is, and a last line that names the status and the
  exit status and holds no input.
- **The JSON form** (`"schema": 1`): the same report whole, with `status`, `exit`, `last_line`,
  and for each finding its kind, code, place, finding, advice, `write` and fields; it decodes back
  into a `Report`, strictly: a report whose status disagrees with its exit status or its findings
  is an error. A decoded report keeps the tool's own `data` as JSON (a `json.RawMessage`), so it
  encodes to the same bytes again. Data that cannot be encoded, or whose encoding panics, is left
  out with an `unclassified-error` finding, so that run never reads as done.
- **The kit's own codes** in `Builtin`: `unknown-flag`, `missing-value`, `invalid-value`,
  `unknown-command`, `missing-operand`, `extra-operand`, `no-such-file`, `time-limit`,
  `size-limit`, `unclassified-error` and `internal-panic`, with their page in `docs/codes.md`.
- **`Suggest` and `FlagError`:** the closest name within two edits, and the standard flag
  package's errors turned into usage findings with the argument's place and a suggestion.
- **`Catalog.Page` and `Catalog.Skill`:** a tool's codes page and an Agent Skill with its error
  table, generated from the source and kept current by golden tests (`make gen`). `Skill` refuses
  a name or a description that the Agent Skills format does not allow: a name of 1 to 64 lower-case
  letters, digits and single hyphens, and a description of 1 to 1024 characters.
- **`Report.MCPResult`:** the same report as the result of an MCP tool call.
- **yardtest**, the test helpers: run a tool in-process or as a built program, plant slips in its
  arguments and input files, apply each finding's `write` and rerun, climb a ladder of limits,
  check a catalog, and check every run against the rules of the text form. Its slip kinds and word
  lists are those of slipcatch; `docs/slipcatch.md` says where the two differ.
- **The example, `examples/cfgcheck`:** a checker for `.conf` files, built with the standard flag
  package and the kit, whose tests run every yardtest check, with its codes page and skill
  generated.
- **More examples:** the kit in an MCP server (`examples/mcp`) and beside Cobra (`examples/cobra`,
  a module of its own), and a demo (`make demo`) whose transcript CI checks.
- **Skills** to adopt the kit and to add a code, with trigger queries in `evals/`.
- **Docs:** the format, the design and its reasons, yardtest, the alignment with slipcatch, MCP,
  Cobra, and releasing.
- **CI** on macOS and Linux: `make check`, the demo transcript, the links, the oldest supported
  Go with the race detector, govulncheck, and the Cobra example; a release workflow that checks a
  tag against this file and creates a draft release.
