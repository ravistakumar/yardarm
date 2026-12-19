# Codes of TOOL

Every code TOOL can report, generated from its source by yardarm. A code keeps its meaning and is never renamed, so
a program or a skill can rely on it. Do not edit this page; it is rewritten from the source.

| Code | Kind | Exit | Finding |
| --- | --- | --- | --- |
| [unknown-flag](#unknown-flag) | usage | 2 | `unknown flag {flag}` |
| [missing-value](#missing-value) | usage | 2 | `missing value for {flag}` |
| [invalid-value](#invalid-value) | usage | 2 | `invalid value {value} for {flag}` |
| [unknown-command](#unknown-command) | usage | 2 | `unknown command {command}` |
| [missing-operand](#missing-operand) | usage | 2 | `missing operand {operand}` |
| [extra-operand](#extra-operand) | usage | 2 | `unexpected operand {operand}` |
| [no-such-file](#no-such-file) | usage | 2 | `no such file {path}` |
| [time-limit](#time-limit) | limit | 3 | `time limit reached before everything was checked` |
| [size-limit](#size-limit) | limit | 3 | `size limit reached before all of the input was read` |
| [unclassified-error](#unclassified-error) | internal | 3 | `{error}` |
| [internal-panic](#internal-panic) | internal | 3 | `internal error in {tool}: {panic}` |

## unknown-flag

Kind `usage`, exit status 2 (usage error).

```text
TOOL: usage: unknown flag --jsno; did you mean --json? [unknown-flag]
```

- Finding: `unknown flag {flag}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `the flags are {flags}`
- Writes: the value of `suggestion`, at the place
- Fields: `flag`, `suggestion`, `flags`

The command line has an option that the command does not define.

What to do: Use the flag the advice names; the tool's help lists every flag.

## missing-value

Kind `usage`, exit status 2 (usage error).

```text
TOOL: usage: missing value for --max-bytes; write --max-bytes N [missing-value]
```

- Finding: `missing value for {flag}`
- Advice: `write {flag} {value}`
- Fields: `flag`, `value`

An option that takes a value came last, or was followed by another option.

What to do: Put the value right after the option.

## invalid-value

Kind `usage`, exit status 2 (usage error).

```text
TOOL: usage: invalid value jsno for --format; did you mean json? [invalid-value]
```

- Finding: `invalid value {value} for {flag}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `{flag} takes {expected}`
- Writes: the value of `suggestion`, at the place
- Fields: `value`, `flag`, `suggestion`, `expected`

An option was given a value it does not accept.

What to do: Give the option a value of the kind the advice names.

## unknown-command

Kind `usage`, exit status 2 (usage error).

```text
TOOL: usage: unknown command chek; did you mean check? [unknown-command]
```

- Finding: `unknown command {command}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `the commands are {commands}`
- Writes: the value of `suggestion`, at the place
- Fields: `command`, `suggestion`, `commands`

The first word after the program's name is not one of its commands.

What to do: Use the command the advice names.

## missing-operand

Kind `usage`, exit status 2 (usage error).

```text
TOOL: usage: missing operand FILE; write cfgcheck check FILE [missing-operand]
```

- Finding: `missing operand {operand}`
- Advice: `write {usage}`
- Fields: `operand`, `usage`

The command needs an argument that was not given.

What to do: Add the argument where the advice shows it.

## extra-operand

Kind `usage`, exit status 2 (usage error).

```text
TOOL: usage: unexpected operand extra; write cfgcheck keys [extra-operand]
```

- Finding: `unexpected operand {operand}`
- Advice: `write {usage}`
- Fields: `operand`, `usage`

The command was given more arguments than it takes.

What to do: Remove the extra argument, or quote a value that holds spaces.

## no-such-file

Kind `usage`, exit status 2 (usage error).

```text
TOOL: usage: no such file app.cnf; did you mean app.conf? [no-such-file]
```

- Finding: `no such file {path}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `name a file that exists`
- Writes: the value of `suggestion`, at the place
- Fields: `path`, `suggestion`

The command line names a file that does not exist.

What to do: Correct the path; a relative path is read from the folder the command runs in.

## time-limit

Kind `limit`, exit status 3 (could not tell).

```text
TOOL: limit: time limit reached before everything was checked; raise the limit of 30s with --timeout [time-limit]
```

- Finding: `time limit reached before everything was checked`
- Advice: `raise the limit of {limit} with {flag}`
- Fields: `limit`, `flag`

The run stopped at its time limit before it checked everything. The limit says nothing against the input; another finding beside it still stands.

What to do: Run again with a larger limit, or give the tool less to check.

## size-limit

Kind `limit`, exit status 3 (could not tell).

```text
TOOL: limit: size limit reached before all of the input was read; raise the limit of 1048576 bytes with --max-bytes [size-limit]
```

- Finding: `size limit reached before all of the input was read`
- Advice: `raise the limit of {limit} with {flag}`
- Fields: `limit`, `flag`

The input is larger than the tool's size limit, so only part of it was checked. The limit says nothing against the input; another finding beside it still stands.

What to do: Run again with a larger limit, or split the input.

## unclassified-error

Kind `internal`, exit status 3 (could not tell).

```text
TOOL: internal: open data.bin: permission denied [unclassified-error]
```

- Finding: `{error}`
- Advice: none
- Fields: `error`

The tool met an error that it does not classify, so it cannot say whether the input is wrong.

What to do: Read the error: if it names something you gave the tool, mend that; if not, tell the tool's authors.

## internal-panic

Kind `internal`, exit status 3 (could not tell).

```text
TOOL: internal: internal error in TOOL: runtime error: index out of range [3] with length 3; report it to the authors of TOOL [internal-panic]
```

- Finding: `internal error in {tool}: {panic}`
- Advice: `report it to the authors of {tool}`
- Fields: `tool`, `panic`

The tool stopped on a bug. Nothing was found wrong in the input.

What to do: Report the bug with the command and its JSON report; do not change the input because of it.
