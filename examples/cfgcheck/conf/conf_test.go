package conf

import (
	"slices"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
)

// base is a small file that passes: server.host and server.port are the only required keys.
const base = "[server]\nhost = \"example.com\"\nport = 8080\n"

// good is testdata/good.conf.
const good = "# a file that cfgcheck accepts\n[server]\nhost = \"example.com\"\nport = 8080\ntags = [\"web\", \"api\"]\n\n[log]\nlevel = \"info\"\nfile = \"app.log\"\n"

// check runs Check on content as the file app.conf and returns the report.
func check(content string, maxBytes int) *yardarm.Report {
	r := yardarm.NewReport(yardarm.Tool{Name: "cfgcheck"})
	Check(r, "app.conf", []byte(content), maxBytes)
	return r
}

// lines returns the text lines of the report's findings.
func lines(r *yardarm.Report) []string {
	var out []string
	for _, f := range r.Findings() {
		line, _ := f.Line("cfgcheck")
		out = append(out, line)
	}
	return out
}

// replaceLine returns content with its line n (from 1) replaced by s.
func replaceLine(content string, n int, s string) string {
	ls := strings.Split(content, "\n")
	ls[n-1] = s
	return strings.Join(ls, "\n")
}

// first is what a test expects of the first finding's place and write.
type first struct {
	line, column, length int
	write                string
}

func TestFindings(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
		first   *first
	}{
		{
			name:    "good",
			content: good,
		},
		{
			name:    "header missing ]",
			content: replaceLine(base, 1, "[server"),
			want:    []string{"app.conf:1:8: input: unclosed header [server; expected ']' [unclosed-header]"},
			first:   &first{1, 8, 0, "]"},
		},
		{
			name:    "header missing ] with no single mend",
			content: replaceLine(base, 1, "[server x"),
			want:    []string{"app.conf:1:10: input: unclosed header [server x; end the header with ']' right after the name [unclosed-header]"},
			first:   &first{1, 10, 0, ""},
		},
		{
			name:    "header missing [",
			content: replaceLine(base, 1, "server]"),
			want:    []string{"app.conf:1:1: input: missing '[' in header server]; expected '[' [unopened-header]"},
			first:   &first{1, 1, 0, "["},
		},
		{
			name:    "indented header missing [",
			content: replaceLine(base, 1, "  server]"),
			want:    []string{"app.conf:1:3: input: missing '[' in header server]; expected '[' [unopened-header]"},
			first:   &first{1, 3, 0, "["},
		},
		{
			name:    "line with no =",
			content: replaceLine(base, 2, `host "example.com"`),
			want:    []string{"app.conf:2:5: input: missing '=' after host; expected '=' [missing-equals]"},
			first:   &first{2, 5, 0, "="},
		},
		{
			name:    "line with no = and no value",
			content: replaceLine(base, 2, "host"),
			want:    []string{"app.conf:2:5: input: missing '=' after host; write key = value, or start a comment line with # [missing-equals]"},
			first:   &first{2, 5, 0, ""},
		},
		{
			name:    "line that starts with =",
			content: replaceLine(base, 2, `= "example.com"`),
			want:    []string{"app.conf:2:1: input: missing key before '='; write the key's name before '=' [empty-key]"},
			first:   &first{2, 1, 0, ""},
		},
		{
			name:    "key in quotes",
			content: replaceLine(base, 2, `"host" = "example.com"`),
			want:    []string{`app.conf:2:1: input: invalid key "host"; write the key's name with letters, digits, '_' and '-' only [invalid-key]`},
			first:   &first{2, 1, 6, ""},
		},
		{
			name:    "key with no value",
			content: replaceLine(base, 3, "port ="),
			want:    []string{"app.conf:3:7: input: missing value for server.port; write a whole number after '=' [empty-value]"},
			first:   &first{3, 7, 0, ""},
		},
		{
			name:    "string missing its closing quote",
			content: replaceLine(base, 2, `host = "example.com`),
			want:    []string{`app.conf:2:20: input: unterminated string in server.host; expected '"' [unterminated-string]`},
			first:   &first{2, 20, 0, `"`},
		},
		{
			name:    "string missing its opening quote",
			content: replaceLine(base, 2, `host = example.com"`),
			want:    []string{`app.conf:2:8: input: unmatched '"' in server.host; expected '"' [unmatched-quote]`},
			first:   &first{2, 8, 0, `"`},
		},
		{
			name:    "invalid escape",
			content: base + "[log]\nfile = \"C:\\logs\"\n",
			want:    []string{`app.conf:5:11: input: invalid escape \l in log.file; write \\ for a backslash and \" for a quote [invalid-escape]`},
			first:   &first{5, 11, 2, ""},
		},
		{
			name:    "list missing ]",
			content: base + `tags = ["web", "api"`,
			want:    []string{"app.conf:4:21: input: unclosed list in server.tags; expected ']' [unclosed-list]"},
			first:   &first{4, 21, 0, "]"},
		},
		{
			name:    "list missing [",
			content: base + `tags = "web", "api"]`,
			want:    []string{"app.conf:4:8: input: missing '[' before list in server.tags; expected '[' [unopened-list]"},
			first:   &first{4, 8, 0, "["},
		},
		{
			name:    "one-item list missing [",
			content: base + `tags = "web"]`,
			want:    []string{"app.conf:4:8: input: missing '[' before list in server.tags; expected '[' [unopened-list]"},
			first:   &first{4, 8, 0, "["},
		},
		{
			name:    "list missing ,",
			content: base + `tags = ["web" "api"]`,
			want:    []string{"app.conf:4:14: input: missing ',' between items of server.tags; expected ',' [missing-comma]"},
			first:   &first{4, 14, 0, ","},
		},
		{
			name:    "list item missing its closing quote before ,",
			content: base + `tags = ["web, "api"]`,
			want:    []string{`app.conf:4:13: input: unterminated string in server.tags; expected '"' [unterminated-string]`},
			first:   &first{4, 13, 0, `"`},
		},
		{
			name:    "last list item missing its closing quote",
			content: base + `tags = ["web", "api]`,
			want:    []string{`app.conf:4:20: input: unterminated string in server.tags; expected '"' [unterminated-string]`},
			first:   &first{4, 20, 0, `"`},
		},
		{
			name:    "list item missing its opening quote",
			content: base + `tags = [web", "api"]`,
			want:    []string{`app.conf:4:9: input: unmatched '"' in server.tags; expected '"' [unmatched-quote]`},
			first:   &first{4, 9, 0, `"`},
		},
		{
			name:    "text without quotes",
			content: replaceLine(base, 2, "host = example.com"),
			want:    []string{`app.conf:2:8: input: invalid value example.com for server.host; did you mean "example.com"? [invalid-literal]`},
			first:   &first{2, 8, 11, `"example.com"`},
		},
		{
			name:    "number with a letter",
			content: replaceLine(base, 3, "port = 80a"),
			want:    []string{"app.conf:3:8: input: invalid value 80a for server.port; write a whole number [invalid-literal]"},
			first:   &first{3, 8, 3, ""},
		},
		{
			name:    "list item without quotes",
			content: base + "tags = [web]",
			want:    []string{`app.conf:4:9: input: invalid value web for server.tags; did you mean "web"? [invalid-literal]`},
			first:   &first{4, 9, 3, `"web"`},
		},
		{
			name:    "list without brackets or quotes",
			content: base + "tags = web",
			want:    []string{`app.conf:4:8: input: invalid value web for server.tags; did you mean ["web"]? [invalid-literal]`},
			first:   &first{4, 8, 3, `["web"]`},
		},
		{
			name:    "comment after a value",
			content: replaceLine(base, 3, "port = 8080 # web port"),
			want:    []string{"app.conf:3:13: input: unexpected '# web port' after the value of server.port; remove it; a comment takes a line of its own [unexpected-text]"},
			first:   &first{3, 13, 10, ""},
		},
		{
			name:    "text after a value",
			content: replaceLine(base, 3, "port = 80 80"),
			want:    []string{"app.conf:3:11: input: unexpected '80' after the value of server.port; remove it [unexpected-text]"},
			first:   &first{3, 11, 2, ""},
		},
		{
			name:    "text after a header",
			content: replaceLine(base, 1, "[server] x"),
			want:    []string{"app.conf:1:10: input: unexpected 'x' after header [server]; remove it [unexpected-text]"},
			first:   &first{1, 10, 1, ""},
		},
		{
			name:    "value before =",
			content: replaceLine(base, 2, `host "example.com" =`),
			want:    []string{`app.conf:2:6: input: unexpected '"example.com"' after key server.host; remove it; a key is one word right before '=' [unexpected-text]`},
			first:   &first{2, 6, 13, ""},
		},
		{
			name:    "list ending in ,",
			content: base + `tags = ["web",]`,
			want:    []string{"app.conf:4:14: input: unexpected ',' before ']' in server.tags; remove it [unexpected-text]"},
			first:   &first{4, 14, 1, ""},
		},
		{
			name:    "list starting with ,",
			content: base + `tags = [, "web"]`,
			want:    []string{"app.conf:4:9: input: unexpected ',' with no item before it in server.tags; remove it [unexpected-text]"},
			first:   &first{4, 9, 1, ""},
		},
		{
			name:    "misspelt section",
			content: replaceLine(base, 1, "[servr]"),
			want:    []string{"app.conf:1:2: input: unknown section [servr]; did you mean server? [unknown-section]"},
			first:   &first{1, 2, 5, "server"},
		},
		{
			name:    "section not in the schema",
			content: "[database]\nurl = \"x\"\n" + base,
			want:    []string{"app.conf:1:2: input: unknown section [database]; the sections are server, log [unknown-section]"},
			first:   &first{1, 2, 8, ""},
		},
		{
			name:    "misspelt section beside the real one",
			content: base + "[servr]\n",
			want:    []string{"app.conf:4:2: input: unknown section [servr]; the sections are server, log [unknown-section]"},
			first:   &first{4, 2, 5, ""},
		},
		{
			name:    "section twice",
			content: base + "[server]\n",
			want:    []string{"app.conf:4:2: input: unexpected duplicate section [server]; move its keys under the first [server], on line 1 [duplicate-section]"},
			first:   &first{4, 2, 6, ""},
		},
		{
			name:    "key before any header",
			content: "host = \"example.com\"\n[server]\nport = 8080\n",
			want:    []string{"app.conf:1:1: input: missing section header before key host; write [server] on a line above it [missing-header]"},
			first:   &first{1, 1, 4, ""},
		},
		{
			name:    "unknown key before any header",
			content: "colour = \"red\"\n" + base,
			want:    []string{"app.conf:1:1: input: missing section header before key colour; the sections are server, log [missing-header]"},
			first:   &first{1, 1, 6, ""},
		},
		{
			name:    "misspelt key",
			content: "[server]\nhost = \"example.com\"\nprot = 8080\n",
			want:    []string{"app.conf:3:1: input: unknown key prot in [server]; did you mean port? [unknown-key]"},
			first:   &first{3, 1, 4, "port"},
		},
		{
			name:    "key of another section",
			content: base + "level = \"info\"\n",
			want:    []string{"app.conf:4:1: input: unknown key level in [server]; level belongs in [log] [unknown-key]"},
			first:   &first{4, 1, 5, ""},
		},
		{
			name:    "key in no section",
			content: base + "colour = \"red\"\n",
			want:    []string{"app.conf:4:1: input: unknown key colour in [server]; the keys of [server] are host, port, tags [unknown-key]"},
			first:   &first{4, 1, 6, ""},
		},
		{
			name:    "misspelt key whose suggestion is already set",
			content: base + "prot = 9090\n",
			want:    []string{"app.conf:4:1: input: unknown key prot in [server]; the keys of [server] are host, port, tags [unknown-key]"},
			first:   &first{4, 1, 4, ""},
		},
		{
			name:    "key twice",
			content: base + "port = 9090\n",
			want:    []string{"app.conf:4:1: input: unexpected duplicate key port in [server]; keep one; the first is on line 3 [duplicate-key]"},
			first:   &first{4, 1, 4, ""},
		},
		{
			name:    "required key missing",
			content: "[server]\nhost = \"example.com\"\n",
			want:    []string{"app.conf:1:1: input: missing key port in [server]; add a line such as port = 8080 [missing-key]"},
			first:   &first{1, 1, 0, ""},
		},
		{
			name:    "required section missing",
			content: "[log]\nlevel = \"info\"\n",
			want: []string{
				`app.conf: input: missing key host in [server]; add a line such as host = "example.com" [missing-key]`,
				"app.conf: input: missing key port in [server]; add a line such as port = 8080 [missing-key]",
			},
			first: &first{0, 0, 0, ""},
		},
		{
			name:    "empty file",
			content: "",
			want: []string{
				`app.conf: input: missing key host in [server]; add a line such as host = "example.com" [missing-key]`,
				"app.conf: input: missing key port in [server]; add a line such as port = 8080 [missing-key]",
			},
		},
		{
			name:    "number in quotes",
			content: replaceLine(base, 3, `port = "8080"`),
			want:    []string{"app.conf:3:8: input: invalid type for server.port: expected a whole number, found text; did you mean 8080? [wrong-type]"},
			first:   &first{3, 8, 6, "8080"},
		},
		{
			name:    "number for text",
			content: replaceLine(base, 2, "host = 80"),
			want:    []string{`app.conf:2:8: input: invalid type for server.host: expected text in double quotes, found a number; did you mean "80"? [wrong-type]`},
			first:   &first{2, 8, 2, `"80"`},
		},
		{
			name:    "text for a list",
			content: base + `tags = "web"`,
			want:    []string{`app.conf:4:8: input: invalid type for server.tags: expected a list of text, found text; did you mean ["web"]? [wrong-type]`},
			first:   &first{4, 8, 5, `["web"]`},
		},
		{
			name:    "number in a list",
			content: base + `tags = ["web", 8]`,
			want:    []string{`app.conf:4:16: input: invalid type for server.tags: expected text in double quotes, found a number; did you mean "8"? [wrong-type]`},
			first:   &first{4, 16, 1, `"8"`},
		},
		{
			name:    "bool for a number",
			content: replaceLine(base, 3, "port = true"),
			want:    []string{"app.conf:3:8: input: invalid type for server.port: expected a whole number, found true; write a whole number [wrong-type]"},
			first:   &first{3, 8, 4, ""},
		},
		{
			name:    "list for text",
			content: replaceLine(base, 2, `host = ["a", "b"]`),
			want:    []string{"app.conf:2:8: input: invalid type for server.host: expected text in double quotes, found a list; write text in double quotes [wrong-type]"},
			first:   &first{2, 8, 10, ""},
		},
		{
			name:    "number too large",
			content: replaceLine(base, 3, "port = 70000"),
			want:    []string{"app.conf:3:8: input: invalid server.port 70000: out of range 1 to 65535; write a whole number from 1 to 65535 [out-of-range]"},
			first:   &first{3, 8, 5, ""},
		},
		{
			name:    "number too small",
			content: replaceLine(base, 3, "port = 0"),
			want:    []string{"app.conf:3:8: input: invalid server.port 0: out of range 1 to 65535; write a whole number from 1 to 65535 [out-of-range]"},
			first:   &first{3, 8, 1, ""},
		},
		{
			name:    "number past int64",
			content: replaceLine(base, 3, "port = 99999999999999999999"),
			want:    []string{"app.conf:3:8: input: invalid server.port 99999999999999999999: out of range 1 to 65535; write a whole number from 1 to 65535 [out-of-range]"},
			first:   &first{3, 8, 20, ""},
		},
		{
			name:    "misspelt word",
			content: base + "[log]\nlevel = \"inof\"\n",
			want:    []string{`app.conf:5:10: input: unknown value "inof" for log.level; did you mean info? [not-one-of]`},
			first:   &first{5, 10, 4, "info"},
		},
		{
			name:    "word in capitals",
			content: base + "[log]\nlevel = \"INFO\"\n",
			want:    []string{`app.conf:5:10: input: unknown value "INFO" for log.level; did you mean info? [not-one-of]`},
			first:   &first{5, 10, 4, "info"},
		},
		{
			name:    "word not close to any",
			content: base + "[log]\nlevel = \"verbose\"\n",
			want:    []string{`app.conf:5:10: input: unknown value "verbose" for log.level; expected one of debug, info, warn, error [not-one-of]`},
			first:   &first{5, 10, 7, ""},
		},
		{
			name:    "a broken line skips the missing-key check",
			content: "[server]\nhost = \"example.com\nprot = 1\n",
			want: []string{
				`app.conf:2:20: input: unterminated string in server.host; expected '"' [unterminated-string]`,
				"app.conf:3:1: input: unknown key prot in [server]; did you mean port? [unknown-key]",
			},
			first: &first{2, 20, 0, `"`},
		},
		{
			name:    "the keys of an unknown section are not checked",
			content: base + "[servr]\nprot = 1\nport = \"x\"\n",
			want:    []string{"app.conf:4:2: input: unknown section [servr]; the sections are server, log [unknown-section]"},
		},
		{
			name:    "carriage returns and a byte order mark",
			content: "\ufeff[server]\r\nhost = \"example.com\"\r\nport = 8080 x\r\n",
			want:    []string{"app.conf:3:13: input: unexpected 'x' after the value of server.port; remove it [unexpected-text]"},
			first:   &first{3, 13, 1, ""},
		},
		{
			name:    "spaces and tabs around every part",
			content: "\t[ server ]\t\n  host\t=\t\"example.com\"  \nport=8080\ntags=[ \"a\" ,\"b\" ]\n",
		},
		{
			name:    "an empty list and a comment between sections",
			content: base + "tags = []\n# the log\n[log]\nlevel = \"debug\"\n",
		},
		{
			name:    "escapes",
			content: base + "[log]\nfile = \"a \\\"b\\\" \\\\c\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := check(tt.content, -1)
			got := lines(r)
			if !slices.Equal(got, tt.want) {
				t.Errorf("findings of\n%s\ngot:\n%s\nwant:\n%s", tt.content, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
			if tt.first == nil {
				return
			}
			fs := r.Findings()
			if len(fs) == 0 {
				t.Fatalf("no finding")
			}
			p := fs[0].Place
			got1 := first{p.Line, p.Column, p.Length, fs[0].Write}
			if got1 != *tt.first {
				t.Errorf("first finding: line %d, column %d, length %d, write %q; want line %d, column %d, length %d, write %q",
					got1.line, got1.column, got1.length, got1.write, tt.first.line, tt.first.column, tt.first.length, tt.first.write)
			}
		})
	}
}

// TestWriteMends applies the first finding's write to each file slip of good (each character of
// )]}([{,;"' dropped, each pair of tokens swapped) and checks that the file then passes, and that
// each refused slip is placed on its own line.
func TestWriteMends(t *testing.T) {
	type slip struct {
		content string
		line    int
	}
	var slips []slip
	n := 1
	for i := 0; i < len(good); i++ {
		if strings.IndexByte(`)]}([{,;"'`, good[i]) >= 0 {
			slips = append(slips, slip{good[:i] + good[i+1:], n})
		}
		if good[i] == '\n' {
			n++
		}
	}
	ls := strings.Split(good, "\n")
	for li, l := range ls {
		toks := strings.Split(l, " ")
		for j := 0; j+1 < len(toks); j++ {
			if toks[j] == "" || toks[j+1] == "" {
				continue
			}
			sw := slices.Clone(toks)
			sw[j], sw[j+1] = sw[j+1], sw[j]
			slips = append(slips, slip{replaceLine(good, li+1, strings.Join(sw, " ")), li + 1})
		}
	}
	writes := 0
	for _, s := range slips {
		r := check(s.content, -1)
		if r.Status() == yardarm.Done {
			continue
		}
		if r.Status() != yardarm.Refused {
			t.Errorf("slip on line %d: status %v, want refused or done", s.line, r.Status())
			continue
		}
		f := r.Findings()[0]
		if f.Place.Line != s.line {
			t.Errorf("slip on line %d: first finding is on line %d: %s", s.line, f.Place.Line, f.Finding)
		}
		if f.Write == "" {
			continue
		}
		writes++
		ls := strings.Split(s.content, "\n")
		l := ls[f.Place.Line-1]
		at := f.Place.Column - 1
		ls[f.Place.Line-1] = l[:at] + f.Write + l[at+f.Place.Length:]
		if r2 := check(strings.Join(ls, "\n"), -1); r2.Status() != yardarm.Done {
			t.Errorf("slip on line %d: writing %q at column %d leaves %v", s.line, f.Write, f.Place.Column, lines(r2))
		}
	}
	if writes < 15 {
		t.Errorf("only %d of %d slips offered a write; the format's slips should mostly have one", writes, len(slips))
	}
}

func TestCut(t *testing.T) {
	if len(good) != 134 {
		t.Fatalf("good is %d bytes; the cases below count 134", len(good))
	}
	tests := []struct {
		name     string
		content  string
		maxBytes int
		want     []string
		status   yardarm.Status
		file     File
	}{
		{
			name:     "no complete line within the limit",
			content:  good,
			maxBytes: 30,
			want:     []string{"app.conf: limit: size limit reached before all of the input was read; raise the limit of 30 bytes with --max-bytes [size-limit]"},
			status:   yardarm.CouldNotTell,
			file:     File{Name: "app.conf", Cut: true},
		},
		{
			name:     "a cut in a line leaves it out, and the missing-key check",
			content:  good,
			maxBytes: 50,
			want:     []string{"app.conf: limit: size limit reached before all of the input was read; raise the limit of 50 bytes with --max-bytes [size-limit]"},
			status:   yardarm.CouldNotTell,
			file:     File{Name: "app.conf", Sections: 1, Cut: true},
		},
		{
			name:     "a refusal in the part read stands",
			content:  "[servr]\nhost = \"example.com\"\nport = 8080\n",
			maxBytes: 12,
			want: []string{
				"app.conf:1:2: input: unknown section [servr]; did you mean server? [unknown-section]",
				"app.conf: limit: size limit reached before all of the input was read; raise the limit of 12 bytes with --max-bytes [size-limit]",
			},
			status: yardarm.Refused,
			file:   File{Name: "app.conf", Sections: 1, Cut: true},
		},
		{
			name:     "a limit of the file's size is not a cut",
			content:  good,
			maxBytes: len(good),
			status:   yardarm.Done,
			file:     File{Name: "app.conf", Sections: 2, Keys: 5},
		},
		{
			name:     "a limit one byte short cuts only the last line feed",
			content:  good,
			maxBytes: len(good) - 1,
			want:     []string{"app.conf: limit: size limit reached before all of the input was read; raise the limit of 133 bytes with --max-bytes [size-limit]"},
			status:   yardarm.CouldNotTell,
			file:     File{Name: "app.conf", Sections: 2, Keys: 4, Cut: true},
		},
		{
			name:     "a limit of 0 reads nothing",
			content:  good,
			maxBytes: 0,
			want:     []string{"app.conf: limit: size limit reached before all of the input was read; raise the limit of 0 bytes with --max-bytes [size-limit]"},
			status:   yardarm.CouldNotTell,
			file:     File{Name: "app.conf", Cut: true},
		},
		{
			name:     "no limit",
			content:  good,
			maxBytes: -1,
			status:   yardarm.Done,
			file:     File{Name: "app.conf", Sections: 2, Keys: 5},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := yardarm.NewReport(yardarm.Tool{Name: "cfgcheck"})
			f := CheckFile(r, "app.conf", []byte(tt.content), tt.maxBytes)
			if got := lines(r); !slices.Equal(got, tt.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
			if r.Status() != tt.status {
				t.Errorf("status %v, want %v", r.Status(), tt.status)
			}
			if f != tt.file {
				t.Errorf("file %+v, want %+v", f, tt.file)
			}
		})
	}
}

// TestCutNeverRefuses checks good at every limit from 0 to past its size: a cut gives done or
// could not tell, never a refusal.
func TestCutNeverRefuses(t *testing.T) {
	for n := 0; n <= len(good)+1; n++ {
		r := check(good, n)
		if s := r.Status(); s != yardarm.Done && s != yardarm.CouldNotTell {
			t.Errorf("--max-bytes %d: status %v: %v", n, s, lines(r))
		}
	}
}

func TestCheckCounts(t *testing.T) {
	r := yardarm.NewReport(yardarm.Tool{Name: "cfgcheck"})
	if keys := Check(r, "good.conf", []byte(good), 1<<20); keys != 5 {
		t.Errorf("Check returned %d keys, want 5", keys)
	}
	if fs := r.Findings(); len(fs) != 0 {
		t.Errorf("good.conf: %v", lines(r))
	}
}

// TestSearchBound checks that a file of many long broken lines is searched for a mend on at most
// maxSearches lines.
func TestSearchBound(t *testing.T) {
	var b strings.Builder
	b.WriteString("[server]\n")
	for i := 0; i < 200; i++ {
		b.WriteString(`k = ["` + strings.Repeat("x", 300) + `" "y" z` + "\n")
	}
	c := checkContent([]byte(b.String()), true)
	if c.searched != maxSearches {
		t.Errorf("searched %d lines, want %d", c.searched, maxSearches)
	}
	if len(c.issues) != 200 {
		t.Errorf("%d issues, want 200", len(c.issues))
	}
}

func TestSchema(t *testing.T) {
	var got []string
	for _, k := range Keys() {
		got = append(got, k.Path()+"  "+k.Type.String()+"  "+k.Rule())
	}
	want := []string{
		"server.host  text  required",
		"server.port  number  required, 1 to 65535",
		"server.tags  list of text  optional",
		"log.level  text  optional, one of debug, info, warn, error",
		"log.file  text  optional",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Keys:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := Sections(); !slices.Equal(got, []string{"server", "log"}) {
		t.Errorf("Sections() = %v", got)
	}
	Keys()[3].OneOf[0] = "changed"
	if Keys()[3].OneOf[0] != "debug" {
		t.Errorf("Keys returns the schema's own slices")
	}
}

func TestCodes(t *testing.T) {
	if p := Codes.Problems(); len(p) > 0 {
		t.Errorf("Codes.Problems():\n%s", strings.Join(p, "\n"))
	}
	for _, id := range []string{"unknown-section", "unknown-key", "duplicate-key", "missing-key", "wrong-type",
		"out-of-range", "not-one-of", "unclosed-header", "unopened-header", "unclosed-list", "unopened-list",
		"missing-comma", "unterminated-string", "unmatched-quote", "missing-equals", "empty-value", "unexpected-text",
		"unknown-flag", "missing-value", "invalid-value", "unknown-command", "missing-operand", "extra-operand",
		"no-such-file", "size-limit", "internal-panic", "unclassified-error"} {
		if _, ok := Codes.Lookup(id); !ok {
			t.Errorf("Codes has no %s", id)
		}
	}
}
