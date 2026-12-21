package yardarm

// Builtin is the catalog of the kit's own codes. A tool puts the ones it reports in its own
// catalog with Catalog.Use. docs/codes.md is Builtin's page; its tool name is the placeholder
// TOOL, which a tool's own page replaces with the tool's name.
//
// Builtin and its codes are shared by every package of a program. Read them and do not change
// them: a tool declares codes of its own in a catalog of its own.
var Builtin = NewCatalog("TOOL")

// The kit's codes for a wrong call. FlagError makes the first three from the flag package's
// errors; a tool makes the others where it reads its commands and operands.
var (
	UnknownFlag = Builtin.Add(Code{
		ID:      "unknown-flag",
		Kind:    KindUsage,
		Finding: "unknown flag {flag}",
		Advice:  []string{"did you mean {suggestion}?", "the flags are {flags}"},
		Write:   "suggestion",
		Means:   "The command line has an option that the command does not define.",
		Fix:     "Use the flag the advice names; the tool's help lists every flag.",
		Example: map[string]any{"flag": "--jsno", "suggestion": "--json", "flags": []string{"--json", "--max-bytes"}},
	})
	MissingValue = Builtin.Add(Code{
		ID:      "missing-value",
		Kind:    KindUsage,
		Finding: "missing value for {flag}",
		Advice:  []string{"write {flag} {value}"},
		Means:   "An option that takes a value came last, or was followed by another option.",
		Fix:     "Put the value right after the option.",
		Example: map[string]any{"flag": "--max-bytes", "value": "N"},
	})
	InvalidValue = Builtin.Add(Code{
		ID:      "invalid-value",
		Kind:    KindUsage,
		Finding: "invalid value {value} for {flag}",
		Advice:  []string{"did you mean {suggestion}?", "{flag} takes {expected}"},
		Write:   "suggestion",
		Means:   "An option was given a value it does not accept.",
		Fix:     "Give the option a value of the kind the advice names.",
		Example: map[string]any{"value": "jsno", "flag": "--format", "suggestion": "json", "expected": "text or json"},
	})
	UnknownCommand = Builtin.Add(Code{
		ID:      "unknown-command",
		Kind:    KindUsage,
		Finding: "unknown command {command}",
		Advice:  []string{"did you mean {suggestion}?", "the commands are {commands}"},
		Write:   "suggestion",
		Means:   "The first word after the program's name is not one of its commands.",
		Fix:     "Use the command the advice names.",
		Example: map[string]any{"command": "chek", "suggestion": "check", "commands": []string{"check", "keys", "version"}},
	})
	MissingOperand = Builtin.Add(Code{
		ID:      "missing-operand",
		Kind:    KindUsage,
		Finding: "missing operand {operand}",
		Advice:  []string{"write {usage}"},
		Means:   "The command needs an argument that was not given.",
		Fix:     "Add the argument where the advice shows it.",
		Example: map[string]any{"operand": "FILE", "usage": "cfgcheck check FILE"},
	})
	ExtraOperand = Builtin.Add(Code{
		ID:      "extra-operand",
		Kind:    KindUsage,
		Finding: "unexpected operand {operand}",
		Advice:  []string{"write {usage}"},
		Means:   "The command was given more arguments than it takes.",
		Fix:     "Remove the extra argument, or quote a value that holds spaces.",
		Example: map[string]any{"operand": "extra", "usage": "cfgcheck keys"},
	})
	NoSuchFile = Builtin.Add(Code{
		ID:      "no-such-file",
		Kind:    KindUsage,
		Finding: "no such file {path}",
		Advice:  []string{"did you mean {suggestion}?", "name a file that exists"},
		Write:   "suggestion",
		Means:   "The command line names a file that does not exist.",
		Fix:     "Correct the path; a relative path is read from the folder the command runs in.",
		Example: map[string]any{"path": "app.cnf", "suggestion": "app.conf"},
	})
)

// The kit's codes for a run that could not decide. Report.AddError makes TimeLimit and
// Unclassified, and Run makes InternalPanic; a tool makes SizeLimit where it reads its input.
var (
	TimeLimit = Builtin.Add(Code{
		ID:      "time-limit",
		Kind:    KindLimit,
		Finding: "time limit reached before everything was checked",
		Advice:  []string{"raise the limit of {limit} with {flag}"},
		Means:   "The run stopped at its time limit before it checked everything. The limit says nothing against the input; another finding beside it still stands.",
		Fix:     "Run again with a larger limit, or give the tool less to check.",
		Example: map[string]any{"limit": "30s", "flag": "--timeout"},
	})
	SizeLimit = Builtin.Add(Code{
		ID:      "size-limit",
		Kind:    KindLimit,
		Finding: "size limit reached before all of the input was read",
		Advice:  []string{"raise the limit of {limit} with {flag}"},
		Means:   "The input is larger than the tool's size limit, so only part of it was checked. The limit says nothing against the input; another finding beside it still stands.",
		Fix:     "Run again with a larger limit, or split the input.",
		Example: map[string]any{"limit": "1048576 bytes", "flag": "--max-bytes"},
	})
	Unclassified = Builtin.Add(Code{
		ID:      "unclassified-error",
		Kind:    KindInternal,
		Finding: "{error}",
		Means:   "The tool met an error that it does not classify, so it cannot say whether the input is wrong.",
		Fix:     "Read the error: if it names something you gave the tool, mend that; if not, tell the tool's authors.",
		Example: map[string]any{"error": "open data.bin: permission denied"},
	})
	InternalPanic = Builtin.Add(Code{
		ID:      "internal-panic",
		Kind:    KindInternal,
		Finding: "internal error in {tool}: {panic}",
		Advice:  []string{"report it to the authors of {tool}"},
		Means:   "The tool stopped on a bug. Nothing was found wrong in the input.",
		Fix:     "Report the bug with the command and its JSON report; do not change the input because of it.",
		Example: map[string]any{"panic": "runtime error: index out of range [3] with length 3"},
	})
)
