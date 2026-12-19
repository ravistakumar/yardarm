package main

// This file is the glue between Cobra and the yardarm kit. Copy it into a Cobra program and call
// execute from main. It turns everything Cobra and pflag report into findings, so that every run
// ends through one report: its text, its JSON and its exit status agree, and a wrong call says
// what to write instead. docs/cobra.md says what each hook gives and what the glue does with it.

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/ravistakumar/yardarm"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// execute runs a Cobra program and ends the run through one report for tool t, returning the exit
// status for os.Exit. args are the arguments after the program's name. newRoot builds the command
// tree for the report, so that the commands' work can add findings to it. Every command must set
// Args to a validator that returns findings, such as commandArgs or operands: for a command
// without Args, Cobra's own check returns plain text.
func execute(t yardarm.Tool, args []string, stdout, stderr io.Writer, newRoot func(*yardarm.Report) *cobra.Command) int {
	return yardarm.Run(t, stdout, stderr, func(r *yardarm.Report) {
		root := newRoot(r)
		root.SilenceErrors = true // the report says what went wrong,
		root.SilenceUsage = true  // and its advice what to write instead
		root.CompletionOptions.DisableDefaultCmd = true
		root.SetArgs(append([]string{}, args...)) // never nil: with nil, Cobra reads os.Args
		root.SetOut(stdout)
		root.SetErr(stderr)
		root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return flagError(cmd, args, err) })
		root.SetHelpCommand(helpCommand(args))
		help := root.HelpFunc()
		root.SetHelpFunc(func(cmd *cobra.Command, words []string) {
			r.Summary = "printed help"
			if !r.JSON {
				help(cmd, words)
				return
			}
			var b strings.Builder // stdout holds the JSON report alone
			cmd.SetOut(&b)
			help(cmd, words)
			cmd.SetOut(stdout)
			r.Data = b.String()
		})
		// pflag sets --json only when its parse gets that far; a run that stops before, at a
		// wrong flag or command, answers in the form the caller asked for all the same.
		r.JSON = wantsJSON(args)
		cmd, err := root.ExecuteC()
		if cmd != nil && cmd != root {
			r.Command = cmd.Name()
		}
		r.AddError(err)
	})
}

// wantsJSON reports whether args ask for the JSON report: the last --json before "--" decides,
// with or without "=true".
func wantsJSON(args []string) bool {
	on := false
	for _, a := range args {
		if a == "--" {
			break
		}
		if name, value, hasValue := strings.Cut(a, "="); name == "--json" {
			on = true
			if hasValue {
				on, _ = strconv.ParseBool(value)
			}
		}
	}
	return on
}

// commandArgs is the Args of a command whose words are its commands, such as the root: Cobra
// found no command in a word that comes here, so it is an unknown command.
func commandArgs(args []string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, words []string) error {
		if len(words) == 0 {
			return nil
		}
		names := commandNames(cmd)
		return yardarm.UnknownCommand.At(operandPlace(cmd, args, 0), "command", words[0],
			"suggestion", yardarm.Suggest(words[0], names), "commands", names)
	}
}

// operands is the Args of a command that takes from least to most operands (most < 0: no limit),
// named operand in the finding for too few. usage is the call the advice writes.
func operands(args []string, least, most int, operand, usage string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, words []string) error {
		switch {
		case len(words) < least:
			return yardarm.MissingOperand.At(yardarm.Place{}, "operand", operand, "usage", usage)
		case most >= 0 && len(words) > most:
			return yardarm.ExtraOperand.At(operandPlace(cmd, args, most), "operand", words[most], "usage", usage)
		}
		return nil
	}
}

// helpCommand is a help command that refuses a topic it does not know. Cobra's own prints the
// root's help for it, and the run passes.
func helpCommand(args []string) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Args: func(cmd *cobra.Command, words []string) error {
			at := cmd.Root()
			for i, w := range words {
				if !at.HasSubCommands() {
					return yardarm.ExtraOperand.At(operandPlace(cmd, args, i), "operand", w, "usage", cmd.CommandPath()+" [command]")
				}
				next := subcommand(at, w)
				if next == nil {
					names := commandNames(at)
					return yardarm.UnknownCommand.At(operandPlace(cmd, args, i), "command", w,
						"suggestion", yardarm.Suggest(w, names), "commands", names)
				}
				at = next
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, words []string) error {
			topic, _, err := cmd.Root().Find(words)
			if err != nil {
				return err
			}
			topic.InitDefaultHelpFlag() // so that its help lists -h
			return topic.Help()
		},
	}
}

// subcommand returns the command of cmd that name names, or nil.
func subcommand(cmd *cobra.Command, name string) *cobra.Command {
	for _, c := range cmd.Commands() {
		if c.Name() == name || c.HasAlias(name) {
			return c
		}
	}
	return nil
}

// commandNames returns the names of the commands of cmd that a caller may use, in help's order.
func commandNames(cmd *cobra.Command) []string {
	var names []string
	for _, c := range cmd.Commands() {
		if !c.Hidden && c.Deprecated == "" {
			names = append(names, c.Name())
		}
	}
	return names
}

// flagError turns an error of pflag into a usage finding, for Cobra's FlagErrorFunc. It returns
// an error it does not know as it is: Report.AddError reports that as unclassified, exit 3.
func flagError(cmd *cobra.Command, args []string, err error) error {
	set := cmd.Flags()
	if !cmd.HasParent() && set.NArg() > 0 {
		// A word came before the flag, and Cobra found no command in it: the word was meant as
		// a command, and it is the first mistake.
		return commandArgs(args)(cmd, set.Args())
	}
	toks := scan(cmd, args)
	var (
		unknown *pflag.NotExistError
		missing *pflag.ValueRequiredError
		invalid *pflag.InvalidValueError
		syntax  *pflag.InvalidSyntaxError
	)
	switch {
	case errors.As(err, &unknown):
		flag := written(unknown.GetSpecifiedName(), unknown.GetSpecifiedShortnames())
		t := find(toks, func(t token) bool { return t.flag == flag })
		flags := flagNames(cmd)
		suggestion := yardarm.Suggest(flag, flags)
		if _, value, ok := strings.Cut(t.text, "="); ok && suggestion != "" && strings.HasPrefix(t.text, "--") {
			suggestion += "=" + value // the advice replaces the whole argument
		}
		return yardarm.UnknownFlag.At(yardarm.Arg(t.arg), "flag", flag, "suggestion", suggestion, "flags", flags)
	case errors.As(err, &missing):
		flag := written(missing.GetSpecifiedName(), missing.GetSpecifiedShortnames())
		t := find(toks, func(t token) bool { return t.flag == flag && t.value == "" })
		return yardarm.MissingValue.At(yardarm.Arg(t.arg), "flag", flag, "value", valueName(missing.GetFlag()))
	case errors.As(err, &invalid):
		f, value := invalid.GetFlag(), invalid.GetValue()
		t := find(toks, func(t token) bool { return isFlag(t.flag, f) && t.value == value })
		flag := t.flag
		if flag == "" {
			flag = "--" + f.Name
		}
		if f.NoOptDefVal == "" && (value == "" || namesFlag(set, value)) {
			// The value was left out: pflag took the next flag, or nothing, as the value.
			return yardarm.MissingValue.At(yardarm.Arg(t.arg), "flag", flag, "value", valueName(f))
		}
		if value == "" {
			value = `""`
		}
		return yardarm.InvalidValue.At(yardarm.Arg(t.arg), "value", value, "flag", flag, "expected", expected(f))
	case errors.As(err, &syntax):
		t := find(toks, func(t token) bool { return t.text == syntax.GetSpecifiedFlag() })
		return yardarm.UnknownFlag.At(yardarm.Arg(t.arg), "flag", syntax.GetSpecifiedFlag(), "flags", flagNames(cmd))
	}
	return err
}

// written returns a flag as the caller wrote it: "--name", or "-n" when it was in a group of
// shorthands such as "-vn".
func written(name, shorthands string) string {
	if shorthands != "" {
		return "-" + name
	}
	return "--" + name
}

// isFlag reports whether flag, as written, is f.
func isFlag(flag string, f *pflag.Flag) bool {
	return flag == "--"+f.Name || (f.Shorthand != "" && flag == "-"+f.Shorthand)
}

// namesFlag reports whether pflag would read s as a flag of set.
func namesFlag(set *pflag.FlagSet, s string) bool {
	if name, ok := strings.CutPrefix(s, "--"); ok {
		name, _, _ = strings.Cut(name, "=")
		return set.Lookup(name) != nil
	}
	return len(s) == 2 && s[0] == '-' && set.ShorthandLookup(s[1:]) != nil
}

// flagNames returns cmd's flags as a caller writes them, sorted: "--help", "--json".
func flagNames(cmd *cobra.Command) []string {
	var flags []string
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if !f.Hidden {
			flags = append(flags, "--"+f.Name)
		}
	})
	return flags
}

// valueName returns the name of f's value, for "write FLAG VALUE": the word in back quotes in
// its usage, such as N, or its type.
func valueName(f *pflag.Flag) string {
	if name, _ := pflag.UnquoteUsage(f); name != "" {
		return strings.ToUpper(name)
	}
	return "VALUE"
}

// expected says what kind of value f takes, from its type.
func expected(f *pflag.Flag) string {
	switch f.Value.Type() {
	case "bool":
		return "true or false"
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "count":
		return "a whole number"
	case "float32", "float64":
		return "a number"
	case "duration":
		return "a duration such as 30s"
	}
	return "a valid value"
}

// flagPlace returns the place of the last argument that sets cmd's flag name, and the flag as
// that argument writes it, for a finding about the flag's value that the command's work makes.
func flagPlace(cmd *cobra.Command, args []string, name string) (yardarm.Place, string) {
	f := cmd.Flags().Lookup(name)
	place, flag := yardarm.Place{}, "--"+name
	for _, t := range scan(cmd, args) {
		if f != nil && isFlag(t.flag, f) {
			place, flag = yardarm.Arg(t.arg), t.flag
		}
	}
	return place, flag
}

// operandPlace returns the place of cmd's operand i (0 is the first), or no place.
func operandPlace(cmd *cobra.Command, args []string, i int) yardarm.Place {
	if places := operandPlaces(cmd, args); i < len(places) {
		return places[i]
	}
	return yardarm.Place{}
}

// operandPlaces returns the place of each of cmd's operands, in order: its index in os.Args.
func operandPlaces(cmd *cobra.Command, args []string) []yardarm.Place {
	var places []yardarm.Place
	for _, t := range scan(cmd, args) {
		if t.flag == "" {
			places = append(places, yardarm.Arg(t.arg))
		}
	}
	return places
}

// token is one flag or operand of a command line, as pflag reads it.
type token struct {
	arg   int    // the argument's index in os.Args: 1 is the first after the program's name
	text  string // the argument
	flag  string // the flag as written, "--max-bytes" or "-m"; "" for an operand
	value string // the flag's value, or the operand
}

// find returns the first token that match accepts, or a token with no argument.
func find(toks []token, match func(token) bool) token {
	for _, t := range toks {
		if match(t) {
			return t
		}
	}
	return token{}
}

// scan reads args, the arguments after the program's name, as pflag reads them with cmd's
// flags, and returns cmd's flags and operands in order. The names of the commands that lead to
// cmd are left out, as Cobra leaves them out. A flag cmd does not have takes no value. Call it
// once Cobra has parsed cmd's flags, which puts the flags cmd inherits in cmd.Flags().
func scan(cmd *cobra.Command, args []string) []token {
	set := cmd.Flags()
	path := strings.Fields(cmd.CommandPath())[1:]
	var toks []token
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--": // the rest are operands
			for j := i + 1; j < len(args); j++ {
				toks = append(toks, token{arg: j + 1, text: args[j], value: args[j]})
			}
			return toks
		case strings.HasPrefix(a, "--"):
			name, value, hasValue := strings.Cut(a[2:], "=")
			t := token{arg: i + 1, text: a, flag: "--" + name, value: value}
			if f := set.Lookup(name); f != nil && !hasValue && f.NoOptDefVal == "" && i+1 < len(args) {
				i++
				t.value = args[i]
			}
			toks = append(toks, t)
		case strings.HasPrefix(a, "-") && a != "-": // shorthands: "-v", "-vn5", "-n=5", "-n 5"
			for j := 1; j < len(a); j++ {
				t := token{arg: i + 1, text: a, flag: "-" + a[j:j+1]}
				f := set.ShorthandLookup(a[j : j+1])
				if j+1 < len(a) && a[j+1] == '=' {
					t.value = a[j+2:]
				} else if f != nil && f.NoOptDefVal == "" {
					t.value = a[j+1:]
					if t.value == "" && i+1 < len(args) {
						i++
						t.value = args[i]
					}
				} else {
					toks = append(toks, t)
					continue
				}
				toks = append(toks, t)
				break
			}
		case len(path) > 0 && a == path[0]:
			path = path[1:]
		default:
			toks = append(toks, token{arg: i + 1, text: a, value: a})
		}
	}
	return toks
}
