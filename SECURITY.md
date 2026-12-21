# Security policy

yardarm writes the text that a coding agent reads after it runs a tool, and the agent may act on
it. A flaw that lets input forge a line, hide a failure or carry control characters into that text
can matter more than its size suggests, so thank you for reporting one privately.

## Reporting a vulnerability

Please do not open a public issue. Report it through GitHub's private vulnerability reporting:
open the repository's **Security** tab and choose **Report a vulnerability**, or go to
<https://github.com/ravistakumar/yardarm/security/advisories/new>.

Say what an attacker can do, give the steps or a test that shows it, and name the commit or version
you tested. You should get a reply within a week. When a fix is ready it is released and the
advisory is published, crediting you unless you ask otherwise.

## Supported versions

The latest release. Fixes go to `main` and into the next release.

## The threats that are specific to yardarm

**Field values come from the input, and the text goes to an agent.** A tool puts what it read
(a key, a path, an argument) into a finding's fields. So:

- The text form never carries a raw control character, invalid UTF-8, a line separator or a
  character that changes the direction of text, in any part of a line (a value, a place, the
  tool's name, a code, the summary): they are written as escapes (`\n`, `\r`, `\t`, `\xNN`,
  `\uNNNN`). Input cannot start a new line, so it cannot forge a finding line or a last line.
- Templates, which the tool's author writes, may not hold control characters at all;
  `Catalog.Problems` reports one, and the codes' tests fail on it.
- Every line of text is at most 200 bytes, apart from the one case
  [docs/format.md](docs/format.md#the-line-budget) names, and a cut says that it is a cut.
- The JSON form keeps every value whole, with JSON's own escaping. A program that decodes it and
  prints a value to a terminal must escape it itself.

**The status must never read as a pass when the run did not pass.** The last line names the
status and the exit status, and both come from the findings' kinds, never from their text. The last
line holds no input (no file name, no value), so a file named `done` cannot make a refusal read as
a pass; a tool's `Report.Summary` must not hold input either. A limit, a missing service, a bug or
an error the tool does not classify gives exit status 3, never 0 or 1.

**The kit has no reach of its own.** The root module uses the standard library only. The kit
uses no network, writes no file, reads no environment variable and keeps no state beyond the
`Builtin` catalog: it writes only to the writers a tool gives it. `TestKitImports` fails when a
file of the kit imports a package outside a fixed list, which holds no `os`, `net` or `syscall`
package. `Run` turns a panic into a finding that holds the panic's value; no stack trace reaches
the text or the JSON.

**What a tool puts in a field is printed.** The kit does not know a secret from a file name:
`Report.AddError` puts the error's whole text in the finding, so an error that holds a token (in a
URL, say) prints it. A tool that may meet secrets must remove them before it adds the finding.

**yardtest runs the tool under test and edits its input.** The argument checks call the tool many
times with slipped arguments; the file checks write a slipped copy of the input file, run the tool
on it, and restore the file afterwards. Point them at a copy in a temporary folder, as the
example's tests do, never at a file you cannot lose.

## What counts as a vulnerability

Examples: a field value that puts a raw control character, an escape sequence or a new line into
the text form; input that makes the last line or the JSON's `status` disagree with the exit
status; the kit (not the tool using it) writing a file, reaching the network or reading the
environment; a stack trace or memory contents in the output; yardtest changing a file other than
the one a test named, or leaving a planted slip in it after the test.

Advice that does not fix the input is a bug, not a vulnerability: report it with the "A message
that misled an agent" issue form.
