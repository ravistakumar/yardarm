// Command cobra is cfgcheck's check and keys commands built on Cobra, with the yardarm kit
// reporting every run: a wrong call, a wrong file, a limit and help all end through one report,
// as in cfgcheck, which is built with the standard flag package. glue.go is the part to copy into
// a Cobra program; this file is the program.
//
//	cfgcheck check [--json] [--max-bytes N] FILE...
//	cfgcheck keys [--json]
//	cfgcheck help [command]
//
// Build it as cfgcheck, the name its findings and help use: go build -o cfgcheck .
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"text/tabwriter"

	"github.com/ravistakumar/yardarm"
	"github.com/ravistakumar/yardarm/examples/cfgcheck/conf"
	"github.com/spf13/cobra"
)

// defaultMaxBytes is the default of check's --max-bytes, as in cfgcheck.
const defaultMaxBytes = 1 << 20

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs the program with args, the arguments after its name, and returns the exit status.
// The report goes to stderr as text, or to stdout as JSON with --json.
func run(args []string, stdout, stderr io.Writer) int {
	tool := yardarm.Tool{Name: "cfgcheck", Whole: "rerun with --json for all of it"}
	return execute(tool, args, stdout, stderr, func(r *yardarm.Report) *cobra.Command {
		return newRoot(r, args, stdout)
	})
}

// newRoot returns the command tree of one run: the root, with the --json flag that every command
// takes, and the commands, whose work adds findings to r. args are the arguments of the run, so
// that a finding can name the argument it is about.
func newRoot(r *yardarm.Report, args []string, stdout io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:   "cfgcheck",
		Short: "cfgcheck checks .conf files against the schema it holds",
		Args:  commandArgs(args),
		RunE: func(*cobra.Command, []string) error {
			return yardarm.MissingOperand.At(yardarm.Place{}, "operand", "COMMAND", "usage", "cfgcheck check FILE")
		},
	}
	root.PersistentFlags().BoolVar(&r.JSON, "json", false, "write the report as JSON on stdout instead of text on stderr")
	root.AddCommand(newCheck(r, args), newKeys(r, args, stdout))
	return root
}

// newCheck returns the check command: it checks each file it names, all in one report.
func newCheck(r *yardarm.Report, args []string) *cobra.Command {
	var maxBytes int64
	cmd := &cobra.Command{
		Use:   "check [--max-bytes N] FILE...",
		Short: "Check each FILE against the schema",
		Args:  operands(args, 1, -1, "FILE", "cfgcheck check FILE"),
		RunE: func(cmd *cobra.Command, files []string) error {
			if maxBytes < 0 {
				place, flag := flagPlace(cmd, args, "max-bytes")
				return yardarm.InvalidValue.At(place, "value", strconv.FormatInt(maxBytes, 10),
					"flag", flag, "expected", "a whole number of bytes, 0 or more")
			}
			checkFiles(r, files, operandPlaces(cmd, args), maxBytes)
			return nil
		},
	}
	cmd.Flags().Int64Var(&maxBytes, "max-bytes", defaultMaxBytes, "check at most `N` bytes of each file")
	return cmd
}

// checkFiles checks the files, whose places in the command line are places. Every file must
// exist before any is checked: a wrong call is answered before the work.
func checkFiles(r *yardarm.Report, files []string, places []yardarm.Place, maxBytes int64) {
	at := func(i int) yardarm.Place {
		if len(places) != len(files) {
			return yardarm.Place{}
		}
		return places[i]
	}
	var found []string
	for i, file := range files {
		info, err := os.Stat(file)
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
			r.Add(yardarm.NoSuchFile.At(at(i), "path", file, "suggestion", suggestFile(file)))
		case err != nil:
			r.AddError(err)
		case info.IsDir():
			r.Add(conf.NotAFile.At(at(i), "path", file))
		default:
			found = append(found, file)
		}
	}
	if r.Status() == yardarm.Usage {
		return
	}

	limit := int(min(maxBytes, math.MaxInt))
	var checked []conf.File
	keys := 0
	for _, file := range found {
		content, err := readAtMost(file, maxBytes)
		if err != nil {
			r.AddError(err)
			continue
		}
		f := conf.CheckFile(r, file, content, limit)
		checked = append(checked, f)
		keys += f.Keys
	}
	switch len(checked) {
	case 0:
		return
	case 1:
		f := checked[0]
		r.Summary = fmt.Sprintf("1 file, %s, %s", count(f.Sections, "section"), count(f.Keys, "key"))
	default:
		r.Summary = fmt.Sprintf("%d files, %s", len(checked), count(keys, "key"))
	}
	r.Data = checked
}

// keyRow is one key as `cfgcheck keys --json` gives it.
type keyRow struct {
	Key      string   `json:"key"`
	Type     string   `json:"type"`
	Rule     string   `json:"rule"`
	Required bool     `json:"required"`
	Min      int64    `json:"min,omitempty"`
	Max      int64    `json:"max,omitempty"`
	OneOf    []string `json:"one_of,omitempty"`
}

// newKeys returns the keys command: it lists the schema's keys, on stdout as text or in the JSON
// report's data.
func newKeys(r *yardarm.Report, args []string, stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "keys",
		Short: "List every key of the schema with its type and rule",
		Args:  operands(args, 0, 0, "", "cfgcheck keys"),
		RunE: func(*cobra.Command, []string) error {
			var rows []keyRow
			for _, k := range conf.Keys() {
				row := keyRow{Key: k.Path(), Type: k.Type.String(), Rule: k.Rule(), Required: k.Required, OneOf: k.OneOf}
				if k.Max > k.Min {
					row.Min, row.Max = k.Min, k.Max
				}
				rows = append(rows, row)
			}
			if !r.JSON {
				w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
				for _, row := range rows {
					fmt.Fprintf(w, "%s\t%s\t%s\n", row.Key, row.Type, row.Rule)
				}
				if err := w.Flush(); err != nil {
					return err
				}
			}
			r.Data = rows
			r.Summary = count(len(rows), "key")
			return nil
		},
	}
}

// readAtMost reads at most n bytes of the file path, and one more when there is one, so that
// the checker knows whether the file goes on past n.
func readAtMost(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if n < math.MaxInt64 {
		n++
	}
	return io.ReadAll(io.LimitReader(f, n))
}

// suggestFile returns the file in path's folder whose name is closest to path, written with the
// same folder part, or "".
func suggestFile(path string) string {
	dir, _ := filepath.Split(path)
	read := dir
	if read == "" {
		read = "."
	}
	entries, err := os.ReadDir(read)
	if err != nil {
		return ""
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, dir+e.Name())
		}
	}
	return yardarm.Suggest(path, files)
}

// count returns n and the noun, in the plural unless n is 1: "1 key", "5 keys".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}
