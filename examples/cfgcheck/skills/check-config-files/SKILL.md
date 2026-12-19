---
name: check-config-files
description: "Checks .conf files ([section] headers, key = value lines, # comments) with cfgcheck, the example tool of the yardarm kit, and reads its findings to fix them. Use when a .conf file in this format fails to load, must be checked before it is used, or when cfgcheck refused a file."
license: Apache-2.0
metadata:
  generator: yardarm
---

# Check .conf files with cfgcheck

cfgcheck checks `.conf` files against the schema it holds: `[section]` headers, `key = value` lines and `#` comment lines, with text in double quotes, whole numbers, `true`, `false` and lists of text such as `["a", "b"]`.

- `cfgcheck check FILE...` checks each file; `--max-bytes N` reads at most N bytes of each.
- `cfgcheck keys` lists every key of the schema with its type and rule.
- `cfgcheck version` prints the version, and `cfgcheck help` the help.

Flags come after the command. cfgcheck is an example of the kit, not a product.

## Exit statuses

| Exit | Status | What to do |
| --- | --- | --- |
| 0 | done | Nothing to mend. |
| 1 | refused | Mend what the findings name, then run the same command again. |
| 2 | usage error | Correct the command line as the advice says. Nothing was checked yet. |
| 3 | could not tell | Nothing was found wrong. A limit, a missing service or a bug stopped the run: raise the limit or report it, and do not change the input because of it. |

## Reading the output

Each finding is one line on stderr:

```text
WHERE: KIND: FINDING; ADVICE [CODE]
```

- WHERE is `FILE:LINE:COLUMN`, or the tool's name when the finding is about the command line.
- KIND is one of usage, input, conflict, limit, unavailable, internal, note.
- ADVICE says what to write instead. `did you mean X?` means: write X in place of what the finding names.
  `expected 'X'` means: insert X at the place.
- CODE names a row of the table below.

The last line names the status and the exit status, such as
`cfgcheck: refused: 2 findings; first: CODE (exit 1)`. Read the exit status, not only the words.
A line `cfgcheck: cut: ...` means some values were shortened or some findings left out: add --json after the command.

## Errors

| Code | Exit | Finding | Cause | Fix |
| --- | --- | --- | --- | --- |
| unclosed-header | 1 | `unclosed header [{section}` | A section header has no closing ']'. | Write ']' at the place the finding names, right after the section name. |
| unopened-header | 1 | `missing '[' in header {section}]` | A line ends with ']' and has no '=': a section header that lost its opening '['. | Write '[' at the start of the line. |
| missing-equals | 1 | `missing '=' after {word}` | A line is not a section header, a comment or a key = value line: it has no '='. | Write '=' between the key and its value, or start the line with '#' to make it a comment. |
| empty-key | 1 | `missing key before '='` | A line starts with '=': the key before it is missing. | Write the key's name before '='; `cfgcheck keys` lists every key. |
| invalid-key | 1 | `invalid key {key}` | The text before '=' is not a key name. A key name is letters, digits, '_' and '-', with no quotes. | Write the key as the schema names it; `cfgcheck keys` lists every key. |
| empty-value | 1 | `missing value for {key}` | A key has '=' but no value after it. | Write the value after '='; `cfgcheck keys` says what each key takes. |
| unterminated-string | 1 | `unterminated string in {key}` | A text value starts with '"' but has no closing '"' on its line. | Write '"' where the text ends. |
| unmatched-quote | 1 | `unmatched '"' in {key}` | A value holds a '"' that does not start it: the text lost its opening '"'. | Write '"' where the text starts. |
| invalid-escape | 1 | `invalid escape {escape} in {key}` | Text holds a backslash that is not followed by '"' or another backslash, the only two escapes. | Write `\\` for a backslash and `\"` for a quote. |
| unclosed-list | 1 | `unclosed list in {key}` | A list has no closing ']'. A list takes one line. | Write ']' after the last item. |
| unopened-list | 1 | `missing '[' before list in {key}` | A value of items separated by ',' ends with ']' but has no opening '['. | Write '[' before the first item. |
| missing-comma | 1 | `missing ',' between items of {key}` | Two items of a list follow each other with no ',' between them. | Write ',' after the item that ends before the place. |
| invalid-literal | 1 | `invalid value {value} for {key}` | A value is not text in double quotes, a whole number, true, false or a list such as ["a", "b"]. | Write the value in the form its key takes; text goes in double quotes. |
| unexpected-text | 1 | `unexpected '{text}' {where}` | A line goes on after its header, its key or its value, or a list holds a ',' with no item. | Remove the extra text, or move a comment to a line of its own that starts with '#'. |
| unknown-section | 1 | `unknown section [{section}]` | A section header names a section that the schema does not have. Its keys are not checked. | Rename the section to the one the advice names; `cfgcheck keys` lists every section and key. |
| duplicate-section | 1 | `unexpected duplicate section [{section}]` | A section header appears twice in one file. | Move the keys under the first header and remove the second header. |
| missing-header | 1 | `missing section header before key {key}` | A key comes before the first section header, so it belongs to no section. | Write the section's header on a line above the key. |
| unknown-key | 1 | `unknown key {key} in [{section}]` | A key is not one of its section's keys in the schema. | Rename the key to the one the advice names, or move it to the section it belongs in. |
| duplicate-key | 1 | `unexpected duplicate key {key} in [{section}]` | A key is set twice in one section. | Remove one of the two lines. |
| missing-key | 1 | `missing key {key} in [{section}]` | A key that every file must set is not in the file. The check is skipped when a line breaks the format or the file was cut by --max-bytes. | Add the key with its value under its section's header. |
| wrong-type | 1 | `invalid type for {key}: expected {want}, found {found}` | A value has the wrong type for its key, such as text where the key takes a number. | Write the value in the type the key takes; `cfgcheck keys` lists each key's type. |
| out-of-range | 1 | `invalid {key} {value}: out of range {min} to {max}` | A number is outside the range its key allows. | Write a number within the range. |
| not-one-of | 1 | `unknown value {value} for {key}` | A key that takes one of a few words has another word. | Write one of the words the advice lists. |
| not-a-file | 2 | `expected a file, found folder {path}` | The command line names a folder where a file must be. | Name each file to check; a shell pattern such as conf.d/*.conf names all the .conf files in a folder. |
| unknown-flag | 2 | `unknown flag {flag}` | The command line has an option that the command does not define. | Use the flag the advice names; the tool's help lists every flag. |
| missing-value | 2 | `missing value for {flag}` | An option that takes a value came last, or was followed by another option. | Put the value right after the option. |
| invalid-value | 2 | `invalid value {value} for {flag}` | An option was given a value it does not accept. | Give the option a value of the kind the advice names. |
| unknown-command | 2 | `unknown command {command}` | The first word after the program's name is not one of its commands. | Use the command the advice names. |
| missing-operand | 2 | `missing operand {operand}` | The command needs an argument that was not given. | Add the argument where the advice shows it. |
| extra-operand | 2 | `unexpected operand {operand}` | The command was given more arguments than it takes. | Remove the extra argument, or quote a value that holds spaces. |
| no-such-file | 2 | `no such file {path}` | The command line names a file that does not exist. | Correct the path; a relative path is read from the folder the command runs in. |
| size-limit | 3 | `size limit reached before all of the input was read` | The input is larger than the tool's size limit, so only part of it was checked. The limit says nothing against the input; another finding beside it still stands. | Run again with a larger limit, or split the input. |
| internal-panic | 3 | `internal error in {tool}: {panic}` | The tool stopped on a bug. Nothing was found wrong in the input. | Report the bug with the command and its JSON report; do not change the input because of it. |
| unclassified-error | 3 | `{error}` | The tool met an error that it does not classify, so it cannot say whether the input is wrong. | Read the error: if it names something you gave the tool, mend that; if not, tell the tool's authors. |

## The JSON report

Add --json after the command. It holds the same findings, whole: `status`, `exit`, `last_line`, and for each finding `kind`, `code`,
`place`, `finding`, `advice`, `write` and `fields`.
