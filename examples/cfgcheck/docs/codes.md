# Codes of cfgcheck

Every code cfgcheck can report, generated from its source by yardarm. A code keeps its meaning and is never renamed, so
a program or a skill can rely on it. Do not edit this page; it is rewritten from the source.

| Code | Kind | Exit | Finding |
| --- | --- | --- | --- |
| [unclosed-header](#unclosed-header) | input | 1 | `unclosed header [{section}` |
| [unopened-header](#unopened-header) | input | 1 | `missing '[' in header {section}]` |
| [missing-equals](#missing-equals) | input | 1 | `missing '=' after {word}` |
| [empty-key](#empty-key) | input | 1 | `missing key before '='` |
| [invalid-key](#invalid-key) | input | 1 | `invalid key {key}` |
| [empty-value](#empty-value) | input | 1 | `missing value for {key}` |
| [unterminated-string](#unterminated-string) | input | 1 | `unterminated string in {key}` |
| [unmatched-quote](#unmatched-quote) | input | 1 | `unmatched '"' in {key}` |
| [invalid-escape](#invalid-escape) | input | 1 | `invalid escape {escape} in {key}` |
| [unclosed-list](#unclosed-list) | input | 1 | `unclosed list in {key}` |
| [unopened-list](#unopened-list) | input | 1 | `missing '[' before list in {key}` |
| [missing-comma](#missing-comma) | input | 1 | `missing ',' between items of {key}` |
| [invalid-literal](#invalid-literal) | input | 1 | `invalid value {value} for {key}` |
| [unexpected-text](#unexpected-text) | input | 1 | `unexpected '{text}' {where}` |
| [unknown-section](#unknown-section) | input | 1 | `unknown section [{section}]` |
| [duplicate-section](#duplicate-section) | input | 1 | `unexpected duplicate section [{section}]` |
| [missing-header](#missing-header) | input | 1 | `missing section header before key {key}` |
| [unknown-key](#unknown-key) | input | 1 | `unknown key {key} in [{section}]` |
| [duplicate-key](#duplicate-key) | input | 1 | `unexpected duplicate key {key} in [{section}]` |
| [missing-key](#missing-key) | input | 1 | `missing key {key} in [{section}]` |
| [wrong-type](#wrong-type) | input | 1 | `invalid type for {key}: expected {want}, found {found}` |
| [out-of-range](#out-of-range) | input | 1 | `invalid {key} {value}: out of range {min} to {max}` |
| [not-one-of](#not-one-of) | input | 1 | `unknown value {value} for {key}` |
| [not-a-file](#not-a-file) | usage | 2 | `expected a file, found folder {path}` |
| [unknown-flag](#unknown-flag) | usage | 2 | `unknown flag {flag}` |
| [missing-value](#missing-value) | usage | 2 | `missing value for {flag}` |
| [invalid-value](#invalid-value) | usage | 2 | `invalid value {value} for {flag}` |
| [unknown-command](#unknown-command) | usage | 2 | `unknown command {command}` |
| [missing-operand](#missing-operand) | usage | 2 | `missing operand {operand}` |
| [extra-operand](#extra-operand) | usage | 2 | `unexpected operand {operand}` |
| [no-such-file](#no-such-file) | usage | 2 | `no such file {path}` |
| [size-limit](#size-limit) | limit | 3 | `size limit reached before all of the input was read` |
| [internal-panic](#internal-panic) | internal | 3 | `internal error in {tool}: {panic}` |
| [unclassified-error](#unclassified-error) | internal | 3 | `{error}` |

## unclosed-header

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unclosed header [server; expected ']' [unclosed-header]
```

- Finding: `unclosed header [{section}`
- Advice: `expected '{insert}'`; when that cannot be filled, `end the header with ']' right after the name`
- Writes: the value of `insert`, at the place
- Fields: `section`, `insert`

A section header has no closing ']'.

What to do: Write ']' at the place the finding names, right after the section name.

## unopened-header

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing '[' in header server]; expected '[' [unopened-header]
```

- Finding: `missing '[' in header {section}]`
- Advice: `expected '{insert}'`; when that cannot be filled, `start the header with '['`
- Writes: the value of `insert`, at the place
- Fields: `section`, `insert`

A line ends with ']' and has no '=': a section header that lost its opening '['.

What to do: Write '[' at the start of the line.

## missing-equals

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing '=' after host; expected '=' [missing-equals]
```

- Finding: `missing '=' after {word}`
- Advice: `expected '{insert}'`; when that cannot be filled, `write key = value, or start a comment line with #`
- Writes: the value of `insert`, at the place
- Fields: `word`, `insert`

A line is not a section header, a comment or a key = value line: it has no '='.

What to do: Write '=' between the key and its value, or start the line with '#' to make it a comment.

## empty-key

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing key before '='; write the key's name before '=' [empty-key]
```

- Finding: `missing key before '='`
- Advice: `write the key's name before '='`
- Fields: none

A line starts with '=': the key before it is missing.

What to do: Write the key's name before '='; `cfgcheck keys` lists every key.

## invalid-key

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: invalid key "host"; write the key's name with letters, digits, '_' and '-' only [invalid-key]
```

- Finding: `invalid key {key}`
- Advice: `write the key's name with letters, digits, '_' and '-' only`
- Fields: `key`

The text before '=' is not a key name. A key name is letters, digits, '_' and '-', with no quotes.

What to do: Write the key as the schema names it; `cfgcheck keys` lists every key.

## empty-value

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing value for server.port; write a whole number after '=' [empty-value]
```

- Finding: `missing value for {key}`
- Advice: `write {want} after '='`
- Fields: `key`, `want`

A key has '=' but no value after it.

What to do: Write the value after '='; `cfgcheck keys` says what each key takes.

## unterminated-string

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unterminated string in server.host; expected '"' [unterminated-string]
```

- Finding: `unterminated string in {key}`
- Advice: `expected '{insert}'`; when that cannot be filled, `end the text with '"' on the same line`
- Writes: the value of `insert`, at the place
- Fields: `key`, `insert`

A text value starts with '"' but has no closing '"' on its line.

What to do: Write '"' where the text ends.

## unmatched-quote

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unmatched '"' in server.host; expected '"' [unmatched-quote]
```

- Finding: `unmatched '"' in {key}`
- Advice: `expected '{insert}'`; when that cannot be filled, `put the text between two '"'`
- Writes: the value of `insert`, at the place
- Fields: `key`, `insert`

A value holds a '"' that does not start it: the text lost its opening '"'.

What to do: Write '"' where the text starts.

## invalid-escape

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: invalid escape \q in log.file; write \\ for a backslash and \" for a quote [invalid-escape]
```

- Finding: `invalid escape {escape} in {key}`
- Advice: `write \\ for a backslash and \" for a quote`
- Fields: `escape`, `key`

Text holds a backslash that is not followed by '"' or another backslash, the only two escapes.

What to do: Write `\\` for a backslash and `\"` for a quote.

## unclosed-list

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unclosed list in server.tags; expected ']' [unclosed-list]
```

- Finding: `unclosed list in {key}`
- Advice: `expected '{insert}'`; when that cannot be filled, `end the list with ']' on the same line`
- Writes: the value of `insert`, at the place
- Fields: `key`, `insert`

A list has no closing ']'. A list takes one line.

What to do: Write ']' after the last item.

## unopened-list

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing '[' before list in server.tags; expected '[' [unopened-list]
```

- Finding: `missing '[' before list in {key}`
- Advice: `expected '{insert}'`; when that cannot be filled, `start the list with '['`
- Writes: the value of `insert`, at the place
- Fields: `key`, `insert`

A value of items separated by ',' ends with ']' but has no opening '['.

What to do: Write '[' before the first item.

## missing-comma

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing ',' between items of server.tags; expected ',' [missing-comma]
```

- Finding: `missing ',' between items of {key}`
- Advice: `expected '{insert}'`; when that cannot be filled, `separate the items with ','`
- Writes: the value of `insert`, at the place
- Fields: `key`, `insert`

Two items of a list follow each other with no ',' between them.

What to do: Write ',' after the item that ends before the place.

## invalid-literal

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: invalid value example.com for server.host; did you mean "example.com"? [invalid-literal]
```

- Finding: `invalid value {value} for {key}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `write {want}`
- Writes: the value of `suggestion`, at the place
- Fields: `value`, `key`, `suggestion`, `want`

A value is not text in double quotes, a whole number, true, false or a list such as ["a", "b"].

What to do: Write the value in the form its key takes; text goes in double quotes.

## unexpected-text

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unexpected '# web port' after the value of server.port; remove it; a comment takes a line of its own [unexpected-text]
```

- Finding: `unexpected '{text}' {where}`
- Advice: `remove it; {hint}`; when that cannot be filled, `remove it`
- Fields: `text`, `where`, `hint`

A line goes on after its header, its key or its value, or a list holds a ',' with no item.

What to do: Remove the extra text, or move a comment to a line of its own that starts with '#'.

## unknown-section

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unknown section [servr]; did you mean server? [unknown-section]
```

- Finding: `unknown section [{section}]`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `the sections are {sections}`
- Writes: the value of `suggestion`, at the place
- Fields: `section`, `suggestion`, `sections`

A section header names a section that the schema does not have. Its keys are not checked.

What to do: Rename the section to the one the advice names; `cfgcheck keys` lists every section and key.

## duplicate-section

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unexpected duplicate section [server]; move its keys under the first [server], on line 2 [duplicate-section]
```

- Finding: `unexpected duplicate section [{section}]`
- Advice: `move its keys under the first [{section}], on line {first}`
- Fields: `section`, `first`

A section header appears twice in one file.

What to do: Move the keys under the first header and remove the second header.

## missing-header

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing section header before key host; write [server] on a line above it [missing-header]
```

- Finding: `missing section header before key {key}`
- Advice: `write [{home}] on a line above it`; when that cannot be filled, `the sections are {sections}`
- Fields: `key`, `home`, `sections`

A key comes before the first section header, so it belongs to no section.

What to do: Write the section's header on a line above the key.

## unknown-key

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unknown key prot in [server]; did you mean port? [unknown-key]
```

- Finding: `unknown key {key} in [{section}]`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `{key} belongs in [{home}]`; when that cannot be filled, `the keys of [{section}] are {keys}`
- Writes: the value of `suggestion`, at the place
- Fields: `key`, `section`, `suggestion`, `home`, `keys`

A key is not one of its section's keys in the schema.

What to do: Rename the key to the one the advice names, or move it to the section it belongs in.

## duplicate-key

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unexpected duplicate key port in [server]; keep one; the first is on line 4 [duplicate-key]
```

- Finding: `unexpected duplicate key {key} in [{section}]`
- Advice: `keep one; the first is on line {first}`
- Fields: `key`, `section`, `first`

A key is set twice in one section.

What to do: Remove one of the two lines.

## missing-key

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: missing key port in [server]; add a line such as port = 8080 [missing-key]
```

- Finding: `missing key {key} in [{section}]`
- Advice: `add a line such as {key} = {sample}`
- Fields: `key`, `section`, `sample`

A key that every file must set is not in the file. The check is skipped when a line breaks the format or the file was cut by --max-bytes.

What to do: Add the key with its value under its section's header.

## wrong-type

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: invalid type for server.port: expected a whole number, found text; did you mean 8080? [wrong-type]
```

- Finding: `invalid type for {key}: expected {want}, found {found}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `write {want}`
- Writes: the value of `suggestion`, at the place
- Fields: `key`, `want`, `found`, `suggestion`

A value has the wrong type for its key, such as text where the key takes a number.

What to do: Write the value in the type the key takes; `cfgcheck keys` lists each key's type.

## out-of-range

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: invalid server.port 70000: out of range 1 to 65535; write a whole number from 1 to 65535 [out-of-range]
```

- Finding: `invalid {key} {value}: out of range {min} to {max}`
- Advice: `write a whole number from {min} to {max}`
- Fields: `key`, `value`, `min`, `max`

A number is outside the range its key allows.

What to do: Write a number within the range.

## not-one-of

Kind `input`, exit status 1 (refused).

```text
file.conf:10:5: input: unknown value "inof" for log.level; did you mean info? [not-one-of]
```

- Finding: `unknown value {value} for {key}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `expected one of {choices}`
- Writes: the value of `suggestion`, at the place
- Fields: `value`, `key`, `suggestion`, `choices`

A key that takes one of a few words has another word.

What to do: Write one of the words the advice lists.

## not-a-file

Kind `usage`, exit status 2 (usage error).

```text
cfgcheck: usage: expected a file, found folder conf.d; name the files in it, such as conf.d/*.conf [not-a-file]
```

- Finding: `expected a file, found folder {path}`
- Advice: `name the files in it, such as {example}`; when that cannot be filled, `name a file, not a folder`
- Fields: `path`, `example`

The command line names a folder where a file must be.

What to do: Name each file to check; a shell pattern such as conf.d/*.conf names all the .conf files in a folder.

## unknown-flag

Kind `usage`, exit status 2 (usage error).

```text
cfgcheck: usage: unknown flag --jsno; did you mean --json? [unknown-flag]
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
cfgcheck: usage: missing value for --max-bytes; write --max-bytes N [missing-value]
```

- Finding: `missing value for {flag}`
- Advice: `write {flag} {value}`
- Fields: `flag`, `value`

An option that takes a value came last, or was followed by another option.

What to do: Put the value right after the option.

## invalid-value

Kind `usage`, exit status 2 (usage error).

```text
cfgcheck: usage: invalid value jsno for --format; did you mean json? [invalid-value]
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
cfgcheck: usage: unknown command chek; did you mean check? [unknown-command]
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
cfgcheck: usage: missing operand FILE; write cfgcheck check FILE [missing-operand]
```

- Finding: `missing operand {operand}`
- Advice: `write {usage}`
- Fields: `operand`, `usage`

The command needs an argument that was not given.

What to do: Add the argument where the advice shows it.

## extra-operand

Kind `usage`, exit status 2 (usage error).

```text
cfgcheck: usage: unexpected operand extra; write cfgcheck keys [extra-operand]
```

- Finding: `unexpected operand {operand}`
- Advice: `write {usage}`
- Fields: `operand`, `usage`

The command was given more arguments than it takes.

What to do: Remove the extra argument, or quote a value that holds spaces.

## no-such-file

Kind `usage`, exit status 2 (usage error).

```text
cfgcheck: usage: no such file app.cnf; did you mean app.conf? [no-such-file]
```

- Finding: `no such file {path}`
- Advice: `did you mean {suggestion}?`; when that cannot be filled, `name a file that exists`
- Writes: the value of `suggestion`, at the place
- Fields: `path`, `suggestion`

The command line names a file that does not exist.

What to do: Correct the path; a relative path is read from the folder the command runs in.

## size-limit

Kind `limit`, exit status 3 (could not tell).

```text
cfgcheck: limit: size limit reached before all of the input was read; raise the limit of 1048576 bytes with --max-bytes [size-limit]
```

- Finding: `size limit reached before all of the input was read`
- Advice: `raise the limit of {limit} with {flag}`
- Fields: `limit`, `flag`

The input is larger than the tool's size limit, so only part of it was checked. The limit says nothing against the input; another finding beside it still stands.

What to do: Run again with a larger limit, or split the input.

## internal-panic

Kind `internal`, exit status 3 (could not tell).

```text
cfgcheck: internal: internal error in cfgcheck: runtime error: index out of range [3] with length 3; report it to the authors of cfgcheck [internal-panic]
```

- Finding: `internal error in {tool}: {panic}`
- Advice: `report it to the authors of {tool}`
- Fields: `tool`, `panic`

The tool stopped on a bug. Nothing was found wrong in the input.

What to do: Report the bug with the command and its JSON report; do not change the input because of it.

## unclassified-error

Kind `internal`, exit status 3 (could not tell).

```text
cfgcheck: internal: open data.bin: permission denied [unclassified-error]
```

- Finding: `{error}`
- Advice: none
- Fields: `error`

The tool met an error that it does not classify, so it cannot say whether the input is wrong.

What to do: Read the error: if it names something you gave the tool, mend that; if not, tell the tool's authors.
