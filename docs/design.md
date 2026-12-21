# Design

yardarm is for tools whose user is an agent: a coding agent that runs a command, reads what comes
back and decides its next step from it. An agent reads differently from a person. It often sees only
the start of a long output, or only its last lines. It acts on what it reads at once, so a wrong
hint costs a wrong edit. It cannot ask what a message meant. Each rule below exists because of one
of these facts. [format.md](format.md) gives the exact output; this page gives the reasons.

## The rules, and why

### One report, two renderings

A run builds one `Report` of findings. Finished, it is written as text on stderr for a reader, or as
JSON on stdout for a program (the tool's `--json`). The text is made from the same data as the
JSON and holds nothing the JSON lacks; the JSON is never cut.

Why: a tool that says one thing in its messages and another in its data teaches its reader to trust
neither. With one report there is one truth, and an agent that needs more than the text gives can
ask for the JSON of the same run.

### A refusal is data

Each finding has a kind from a closed list, a stable code, typed fields and a place. Its text is
rendered from the code's templates; the tool never writes the words by hand.

Why: a program or a skill that keys on a code keeps working while the words improve. Words are for
reading; codes are for deciding. A closed list of kinds lets the kit, not each tool, decide what a
finding means for the exit status.

### The finding is kept apart from the advice

A finding says what is wrong (`unknown key prot in [server]`). The advice says what to write
instead (`did you mean port?`). They are separate fields and separate clauses of the line, and the
literal to write is a field of its own, `write`, with the place it goes.

Why: the finding is a fact about the input, and the advice is a proposal. Keeping them apart lets a
reader trust the first and weigh the second. Giving the literal as data lets a program apply it
without parsing prose, and lets a test apply it too (below).

### The first 200 bytes carry the kind, the place and the remedy

Every line of text is at most 200 bytes (`HeadBytes`), and it is ordered
`WHERE: KIND: FINDING; ADVICE [CODE]`. A long value is cut in the middle, and the cut is marked; the
value to write is never cut. If anything was cut or left out, one line says so and says where the
whole report is.

Why: agents read little of a long error. A harness may keep only the head of an output, and an
agent often acts on the first line it understands. So the line leads with where and what kind, and
keeps the remedy inside the budget. A cut that is not marked would hand the agent a wrong value as
if it were whole; a marked cut tells it to look in the JSON.

### Four exit statuses, and "could not tell" has its own

0 done, 1 refused, 2 usage error, 3 could not tell. Each kind decides one status: usage gives 2;
input and conflict give 1; limit, unavailable and internal give 3; a note changes nothing. When
findings of several kinds meet, a usage error wins, then a refusal, then "could not tell".

Why: a time limit, a size limit, a missing service or a bug says nothing about the input. If it
came back as exit 1, an agent would "fix" input that was right. Exit 3 says that nothing was found
wrong. An error the tool does not classify is also 3: the kit cannot know that the caller was at
fault. A refusal found in the part that was read still stands, so a limit never hides a real
problem either.

### The last line agrees with the exit status

The last line names the status and the exit status, and holds no input: no file name and no value,
only the kit's words, the tool's own summary and the first code. From cfgcheck:

```text
$ cfgcheck check testdata/typo-key.conf
testdata/typo-key.conf:4:1: input: unknown key prot in [server]; did you mean port? [unknown-key]
cfgcheck: refused: 1 finding; first: unknown-key (exit 1)
```

A done run's last line holds no word that reads as an error, and a failed run's last line holds no
word that reads as a pass; yardtest checks both with the same word lists slipcatch uses.

Why: many agents and harnesses look at the tail of an output, and a word such as "done" or
"error" there is read as the verdict. The exit status is the truth, so the last line repeats it.
Input stays out because it can hold any word: a file named `done.conf` in the last line of a
refusal would read as a pass. The place is in the first finding line, at the head of the output.

### Values cannot break the text

Field values, file names and the tool's own summary can all come from the input. In text, every
part of every line is written with control characters, invalid UTF-8, the line and paragraph
separators and the characters that change the direction of text escaped (`\n`, `\r`, `\t`, `\xNN`,
`\uNNNN`), and templates may not hold control characters at all.

Why: an input that could put a new line into a value could forge a finding, or a last line that
says "done". An agent has no way to tell a forged line from a real one.

### Advice is tried before it ships

yardtest plants small slips in good input (a swapped letter in a flag, a dropped bracket in a file),
runs the tool, and checks what it says: refused with the right status, the slipped token or its
place within the head, the last line agreeing. When a finding has a `write`, yardtest applies it
and reruns: the run must come back as it did before the slip.

Why: advice that does not work is worse than none, because an agent follows it. A message checked
by a person once drifts as the code changes; a test that applies the advice on every change does
not.

### The codes page is generated and checked

`Catalog.Page` writes a page with every code, its kind, its exit status, the line an agent sees
and what to do. `Catalog.Skill` writes an Agent Skill with the same table. A golden test compares
the committed copies with the source, so `make check` fails when they drift.

Why: a page of error codes written by hand goes stale, and a stale page misleads exactly the reader
that looks a code up. Generated and checked, it cannot drift.

### Small, and beside what you have

The root module uses the Go standard library only. The kit parses no flags and no commands: it
works beside `flag`, Cobra or anything else, and `FlagError` only reads the standard flag
package's errors.

Why: a reporting layer should not choose a tool's command-line style or add to its dependencies.

## What yardarm does not do

- It does no flag or command parsing of its own.
- It has no Cobra dependency in the root module; [the Cobra example](cobra.md) is a module of its
  own.
- No color, and no localization: the text is the same bytes on every terminal and in every log.
- No network, and no logging framework.
- It is not a claims checker, and not a message lab. Scoring how well an existing tool's messages
  serve an agent is the work of slipcatch ([slipcatch.md](slipcatch.md)).

## Credits

The ideas behind these rules come from Rattle (<https://github.com/anthropics/rattle>), a research
preview published in December 2026, and from its proof checker AnTT, which treats an AI agent as
its main user and measures that user's experience. From them yardarm takes ideas, not text or
code: one report with two renderings; refusals as data with stable codes; the finding apart from the
advice; the kind, the place and the remedy within the first 200 bytes; a status of its own for
"could not tell"; advice tried by tests before it ships, with the literal to write as data; and a
codes page generated from the source and checked. yardarm is an independent project, and the
authors of Rattle have not reviewed it.

yardarm shares its repository standard and its link checker with
[throwline](https://github.com/ravistakumar/throwline), a tool that adds one tested hint when an
agent's command fails. Its slip kinds and word lists match
[slipcatch](https://github.com/ravistakumar/slipcatch), a message lab by the same author;
[slipcatch.md](slipcatch.md) says where the two differ. [NOTICE](../NOTICE) lists the files adapted
from throwline.
