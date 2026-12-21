package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// Cipi 6 (cipi/api 1.63.0): Shield and the WAF, the Security Scanner,
// balancers, the Optimizer, traffic and analytics, point-in-time recovery, the
// slow query log, WordPress, Docker services, Cipi Mailer, Cipi Storage, swap,
// the SSH port, the visitor's address behind a proxy, the state of encryption
// and of log forwarding.
//
// Some hundred and seventy operations with one shape — a route, an ability,
// values that are checked one by one, an answer that is JSON or a job — so
// they are a table (cipi6_ops.go) and one way of running them (here), as on
// the server (CipiApi\Services\CipiOps). What a value may be is checked here
// first, with the same patterns the API uses: a mistake is said before a
// request is made.
const cipi6MinAPI = "1.63.0"

// c6Kind says how a value is read from the command line and how it is sent.
type c6Kind int

const (
	c6Str    c6Kind = iota // one word
	c6Int                  // a number in a range
	c6Bool                 // a flag: sent only when given
	c6OnOff                // "on" or "off": sent as true or false
	c6List                 // several values: the words left, or one flag with commas
	c6JSON                 // a JSON object: a file, "-" for standard input, or the object itself
	c6Pairs                // key=value words: sent as an object
	c6Secret               // never an argument: asked for, or read from standard input
	c6File                 // a file's text: a file of this machine, or "-" for standard input; sent as its text
)

// c6Arg is one value of an operation.
type c6Arg struct {
	Name string // the API's name for it
	Flag string // "" for a positional (in the order of Args), else the flag's name
	Kind c6Kind
	Re   *regexp.Regexp // what it has to look like (c6Str, and each item of c6List)
	Not  *regexp.Regexp // what it may not hold anywhere (the API's lookaheads, which Go's regexp has not)
	Is   string         // what it is, for the refusal
	Size int            // c6File: the most it may be, in KB
	Req  bool
	Min  int
	Max  int
	Enum []string
	Help string
	Show string // how a positional is shown in Use, when not <name>
}

// c6Op is one operation: a command of cipi-cli and a route of the API.
type c6Op struct {
	Group   string // "shield", "db pitr": the command it hangs under
	Verb    string // "apply"
	Aliases []string
	Short   string
	Long    string
	Method  string
	Path    string // "/apps/{name}/shield": {x} is the value x
	Ability string
	Args    []c6Arg
	Fixed   map[string]interface{} // sent as they are (an "on" and an "off" command for one route)
	Job     bool
	Wait    time.Duration
	Text    bool   // the answer is what the server's CLI printed (data.output)
	Confirm string // asked before it runs, unless --yes
	Doing   string // said before a job: "Applying the rules of '{name}'..."
	Done    string // said after, when the server printed nothing
	Render  func(data interface{}, in map[string]interface{})
	Out     bool     // --out <file>: what the server printed is written to a file
	Bare    bool     // also what its group does when no verb is given
	OneOf   []string // of these values, one is given — and one only
	When    string   // the positional that may be left out…
	Without *c6Op    // …and the operation that runs then (a "show" for a "set")
}

var (
	c6ReApp      = regexp.MustCompile(`^[a-z][a-z0-9]{2,31}$`)
	c6ReDB       = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
	c6ReService  = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)
	c6ReIssue    = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,31}-[0-9]{1,6}$`)
	c6ReID       = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._-]{0,63}$`)
	c6ReBackend  = regexp.MustCompile(`^[0-9A-Za-z\[][0-9A-Za-z.:_\[\]-]{0,99}$`)
	c6ReHostPort = regexp.MustCompile(`^[0-9A-Za-z\[][0-9A-Za-z.:\[\]-]{0,99}$`)
	c6ReLang     = regexp.MustCompile(`^[a-z]{2}(-[a-z]{2})?$`)
	c6ReURLPath  = regexp.MustCompile(`^/[A-Za-z0-9._~%/?&=+:@,!*-]{0,500}$`)
	c6ReDateTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(:\d{2})?$`)
	c6ReDate     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	c6ReTime     = regexp.MustCompile(`^\d{2}:\d{2}$`)
	c6ReAgo      = regexp.MustCompile(`^\d{1,5}[mhd]$`)
	c6ReSize     = regexp.MustCompile(`^[1-9]\d{0,5}[MG]$`)
	c6ReMem      = regexp.MustCompile(`^[1-9]\d{0,4}[mg]$`)
	c6ReCPUs     = regexp.MustCompile(`^\d{1,2}(\.\d{1,2})?$`)
	c6ReTag      = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	c6ReDomain   = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	c6ReCIDR     = regexp.MustCompile(`^[0-9A-Fa-f][0-9A-Fa-f:.]{1,44}(/\d{1,3})?$`)
	c6ReHeader   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,63}$`)
	c6ReHTTPSURL = regexp.MustCompile(`^https://[A-Za-z0-9.-]{1,253}(:\d{1,5})?(/[A-Za-z0-9._~%/?&=+:@,!-]{0,500})?$`)
	c6ReWord     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	c6ReUser     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]{0,59}$`)
	c6ReSeconds  = regexp.MustCompile(`^\d{1,3}(\.\d{1,2})?$`)
	c6ReFormats  = regexp.MustCompile(`^(webp|avif)(,(webp|avif))?$`)
	c6ReEnvKey   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	c6ReEnvVal   = regexp.MustCompile(`^[^\x00-\x1f\x7f]{0,500}$`)
	c6ReText     = regexp.MustCompile(`^[^\x00-\x1f\x7f-][^\x00-\x1f\x7f]{0,299}$`)
	c6ReToken    = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	c6ReCategory = regexp.MustCompile(`^[a-z-]{2,20}$`)
	c6ReSetting  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_:.-]{0,31}$`)
	c6ReMailDom  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	c6ReMailUser = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}@[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	c6ReAddress  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._%+-]{0,63}@[A-Za-z0-9]([A-Za-z0-9.-]{1,251}[A-Za-z0-9])$`)
	c6ReSelector = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
	c6ReQueueID  = regexp.MustCompile(`^[0-9A-Za-z]{6,20}$`)
	c6ReLogin    = regexp.MustCompile(`^[A-Za-z0-9_][^\s:\x00-\x1f\x7f]{0,199}$`)
	c6ReSecret   = regexp.MustCompile(`^[^\x00-\x1f\x7f]{1,500}$`)
	c6ReBucket   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	c6ReKey      = regexp.MustCompile(`^(GK[0-9a-f]{24}|[a-z0-9][a-z0-9._-]{0,62})$`)
	c6ReKeyName  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)
	c6ReQuota    = regexp.MustCompile(`^([1-9]\d{0,6}[MGT]|none)$`)
	c6ReCount    = regexp.MustCompile(`^([1-9]\d{0,11}|none)$`)
	c6ReOrigin   = regexp.MustCompile(`^(\*|https?://[A-Za-z0-9.*-]{1,253}(:\d{1,5})?)$`)
	c6RePrefix   = regexp.MustCompile(`^[A-Za-z0-9._/][A-Za-z0-9._/-]{0,199}$`)
	c6ReImage    = regexp.MustCompile(`^([a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?(:\d{1,5})?/)?[a-z0-9]([a-z0-9._/-]{0,198}[a-z0-9])?(:[A-Za-z0-9_][A-Za-z0-9._-]{0,127})?(@sha256:[a-f0-9]{64})?$`)
	c6RePorts    = regexp.MustCompile(`^\d{1,5}(,\d{1,5}){0,7}$`)
	c6ReCPath    = regexp.MustCompile(`^/[A-Za-z0-9._/-]{1,200}$`)
	c6ReGit      = regexp.MustCompile(`^(https://[A-Za-z0-9.-]{1,253}(:\d{1,5})?/|git@[A-Za-z0-9.-]{1,253}:|ssh://git@[A-Za-z0-9.-]{1,253}(:\d{1,5})?/)[A-Za-z0-9._~/-]{1,300}$`)
	c6ReGitRef   = regexp.MustCompile(`^[A-Za-z0-9._]([A-Za-z0-9._/-]{0,98}[A-Za-z0-9._-])?$`)
	c6ReRelPath  = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]{0,199}$`)
	c6ReRegistry = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?(:\d{1,5})?$`)
	c6ReRegToken = regexp.MustCompile(`^[^\x00-\x1f\x7f]+$`)
	c6NotUp      = regexp.MustCompile(`\.\.`)    // a path that goes up
	c6NotUpSlash = regexp.MustCompile(`\.\.|//`) // …or holds an empty part
	c6ReBalancer = c6ReApp
)

// c6JSONMax is the most a JSON value may weigh: the API hands it to the
// server's CLI as one argument, and takes 100 KB.
const c6JSONMax = 100000

// The values, said shortly: pos is a positional, flg a flag.
func pos(name string, re *regexp.Regexp, is string) c6Arg {
	return c6Arg{Name: name, Kind: c6Str, Re: re, Is: is, Req: true}
}

func posOpt(name string, re *regexp.Regexp, is string) c6Arg {
	return c6Arg{Name: name, Kind: c6Str, Re: re, Is: is}
}

func posApp() c6Arg {
	return c6Arg{Name: "name", Kind: c6Str, Re: c6ReApp, Is: "an app's name", Req: true, Show: "app"}
}

func posEnum(name string, values ...string) c6Arg {
	return c6Arg{Name: name, Kind: c6Str, Enum: values, Req: true, Show: strings.Join(values, "|")}
}

func posOnOff(name string) c6Arg {
	return c6Arg{Name: name, Kind: c6OnOff, Req: true, Show: "on|off"}
}

func posList(name string, re *regexp.Regexp, is string) c6Arg {
	return c6Arg{Name: name, Kind: c6List, Re: re, Is: is, Req: true}
}

func posJSON(name, show string) c6Arg {
	return c6Arg{Name: name, Kind: c6JSON, Req: true, Show: show}
}

func flg(name, flag string, re *regexp.Regexp, is, help string) c6Arg {
	return c6Arg{Name: name, Flag: flag, Kind: c6Str, Re: re, Is: is, Help: help}
}

func flgEnum(name, flag, help string, values ...string) c6Arg {
	return c6Arg{Name: name, Flag: flag, Kind: c6Str, Enum: values, Help: help + " (" + strings.Join(values, ", ") + ")"}
}

func flgInt(name, flag string, min, max int, help string) c6Arg {
	return c6Arg{Name: name, Flag: flag, Kind: c6Int, Min: min, Max: max, Help: help}
}

func flgBool(name, flag, help string) c6Arg {
	return c6Arg{Name: name, Flag: flag, Kind: c6Bool, Help: help}
}

func flgList(name, flag string, re *regexp.Regexp, is, help string) c6Arg {
	return c6Arg{Name: name, Flag: flag, Kind: c6List, Re: re, Is: is, Help: help}
}

// need makes a value required.
func need(a c6Arg) c6Arg {
	a.Req = true
	return a
}

// c6Use is the usage line of an operation: its verb and its positionals.
func (op c6Op) c6Use() string {
	parts := []string{op.Verb}
	for _, a := range op.Args {
		if a.Flag != "" || a.Kind == c6Secret {
			continue
		}
		show := a.Show
		if show == "" {
			show = strings.ReplaceAll(a.Name, "_", "-")
		}
		if a.Enum == nil && a.Kind != c6OnOff {
			show = "<" + show + ">"
		}
		if a.Kind == c6List || a.Kind == c6Pairs {
			show += "..."
		}
		if !a.Req {
			show = "[" + show + "]"
		}
		parts = append(parts, show)
	}
	return strings.Join(parts, " ")
}

// positionals counts the words an operation takes: the least, and the most
// (-1 when the last one takes every word left).
func (op c6Op) positionals() (min, max int) {
	for _, a := range op.Args {
		if a.Flag != "" || a.Kind == c6Secret {
			continue
		}
		if a.Req {
			min++
		}
		if a.Kind == c6List || a.Kind == c6Pairs {
			return min, -1
		}
		max++
	}
	return min, max
}

// c6CheckWord says whether one word is what the value has to be.
func c6CheckWord(a c6Arg, word string) error {
	label := a.Name
	if a.Flag != "" {
		label = "--" + a.Flag
	}
	if a.Enum != nil {
		for _, e := range a.Enum {
			if word == e {
				return nil
			}
		}
		return fmt.Errorf("%s is one of: %s", label, strings.Join(a.Enum, ", "))
	}
	if (a.Re != nil && !a.Re.MatchString(word)) || (a.Not != nil && a.Not.MatchString(word)) {
		is := a.Is
		if is == "" {
			is = "not what was given"
		}
		return fmt.Errorf("%s: %q is not %s", label, word, is)
	}
	return nil
}

// c6ReadJSON reads a JSON object from a file, from standard input ("-") or
// from the word itself when it starts with a brace.
func c6ReadJSON(a c6Arg, word string, stdin io.Reader) (json.RawMessage, error) {
	var raw []byte
	var err error
	switch {
	case word == "-":
		raw, err = io.ReadAll(io.LimitReader(stdin, c6JSONMax+1))
	case strings.HasPrefix(strings.TrimSpace(word), "{"), strings.HasPrefix(strings.TrimSpace(word), "["):
		raw = []byte(word)
	default:
		var f *os.File
		if f, err = os.Open(word); err == nil {
			defer f.Close()
			raw, err = io.ReadAll(io.LimitReader(f, c6JSONMax+1))
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %v", a.Name, err)
	}
	if len(raw) > c6JSONMax {
		return nil, fmt.Errorf("%s is too large: %d KB at most", a.Name, c6JSONMax/1000)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("%s is a JSON object ({…}) — a file, - for standard input, or the object itself: %v", a.Name, err)
	}
	// As it was written: an empty object stays an object.
	compact, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	return compact, nil
}

// c6ReadFile reads a file's text — a file of this machine, or standard input
// ("-") — to send as it is, every line of it: a compose file.
func c6ReadFile(a c6Arg, word string, stdin io.Reader) (string, error) {
	max := int64(a.Size) * 1024
	var raw []byte
	var err error
	if word == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, max+1))
	} else {
		var f *os.File
		if f, err = os.Open(word); err == nil {
			defer f.Close()
			raw, err = io.ReadAll(io.LimitReader(f, max+1))
		}
	}
	if err != nil {
		return "", fmt.Errorf("%s: %v", a.Name, err)
	}
	if int64(len(raw)) > max {
		return "", fmt.Errorf("%s is too large: %d KB at most", a.Name, a.Size)
	}
	if strings.TrimSpace(string(raw)) == "" || strings.ContainsRune(string(raw), 0) || !utf8.Valid(raw) {
		return "", fmt.Errorf("%s: %s is empty, or is not text", a.Name, word)
	}
	return string(raw), nil
}

// c6Collect reads the values of an operation from the words and the flags of
// a command, checks each, and gives them by name.
func c6Collect(op c6Op, cmd *cobra.Command, words []string, stdin io.Reader) (map[string]interface{}, error) {
	in := map[string]interface{}{}
	for k, v := range op.Fixed {
		in[k] = v
	}
	next := 0
	for _, a := range op.Args {
		switch {
		case a.Kind == c6Secret:
			continue
		case a.Flag == "":
			if a.Kind == c6List || a.Kind == c6Pairs {
				rest := words[next:]
				next = len(words)
				if len(rest) == 0 {
					if a.Req {
						return nil, fmt.Errorf("%s: give at least one", a.Name)
					}
					continue
				}
				v, err := c6Many(a, rest)
				if err != nil {
					return nil, err
				}
				in[a.Name] = v
				continue
			}
			if next >= len(words) {
				if a.Req {
					return nil, fmt.Errorf("%s is required", a.Name)
				}
				continue
			}
			v, err := c6One(a, words[next], stdin)
			if err != nil {
				return nil, err
			}
			in[a.Name] = v
			next++
		default:
			f := cmd.Flags().Lookup(a.Flag)
			if f == nil || !f.Changed {
				if a.Req {
					return nil, fmt.Errorf("--%s is required", a.Flag)
				}
				continue
			}
			if a.Kind == c6Bool {
				if b, _ := cmd.Flags().GetBool(a.Flag); b {
					in[a.Name] = true
				}
				continue
			}
			if a.Kind == c6Pairs {
				many, _ := cmd.Flags().GetStringArray(a.Flag)
				v, err := c6Many(a, many)
				if err != nil {
					return nil, err
				}
				in[a.Name] = v
				continue
			}
			raw := f.Value.String()
			if a.Kind == c6List {
				v, err := c6Many(a, strings.FieldsFunc(raw, func(r rune) bool { return r == ',' }))
				if err != nil {
					return nil, err
				}
				in[a.Name] = v
				continue
			}
			v, err := c6One(a, raw, stdin)
			if err != nil {
				return nil, err
			}
			in[a.Name] = v
		}
	}
	if next < len(words) {
		return nil, fmt.Errorf("%q: one word too many", words[next])
	}
	if len(op.OneOf) > 0 {
		var given, flags []string
		for _, name := range op.OneOf {
			flag := name
			for _, a := range op.Args {
				if a.Name == name && a.Flag != "" {
					flag = a.Flag
				}
			}
			flags = append(flags, "--"+flag)
			if _, ok := in[name]; ok {
				given = append(given, "--"+flag)
			}
		}
		if len(given) != 1 {
			return nil, fmt.Errorf("one of %s is required — and one only", strings.Join(flags, ", "))
		}
	}
	return in, nil
}

func c6One(a c6Arg, word string, stdin io.Reader) (interface{}, error) {
	switch a.Kind {
	case c6Int:
		n, err := strconv.Atoi(word)
		label := a.Name
		if a.Flag != "" {
			label = "--" + a.Flag
		}
		if err != nil || n < a.Min || n > a.Max {
			return nil, fmt.Errorf("%s is a number, %d to %d", label, a.Min, a.Max)
		}
		return n, nil
	case c6OnOff:
		switch word {
		case "on":
			return true, nil
		case "off":
			return false, nil
		}
		return nil, fmt.Errorf("%s is on or off", a.Name)
	case c6JSON:
		return c6ReadJSON(a, word, stdin)
	case c6File:
		return c6ReadFile(a, word, stdin)
	}
	if err := c6CheckWord(a, word); err != nil {
		return nil, err
	}
	return word, nil
}

func c6Many(a c6Arg, words []string) (interface{}, error) {
	if len(words) == 0 || len(words) > 64 {
		return nil, fmt.Errorf("%s is a list of 1 to 64", a.Name)
	}
	if a.Kind == c6Pairs {
		out := map[string]string{}
		for _, w := range words {
			k, v, found := strings.Cut(w, "=")
			if !found || !c6ReEnvKey.MatchString(k) {
				return nil, fmt.Errorf("%q is not <name>=<value>", w)
			}
			if !c6ReEnvVal.MatchString(v) {
				return nil, fmt.Errorf("the value of %s is one line, 500 characters at most", k)
			}
			if _, twice := out[k]; twice {
				return nil, fmt.Errorf("%s is given twice", k)
			}
			out[k] = v
		}
		return out, nil
	}
	seen := map[string]bool{}
	var out []string
	for _, w := range words {
		w = strings.TrimSpace(w)
		if err := c6CheckWord(a, w); err != nil {
			return nil, err
		}
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out, nil
}

// c6Request is what an operation sends: the path with its values in it, the
// query of a GET, the body of the others.
func c6Request(op c6Op, in map[string]interface{}) (path string, body map[string]interface{}, err error) {
	path = "/api" + op.Path
	used := map[string]bool{}
	for {
		i := strings.Index(path, "{")
		if i < 0 {
			break
		}
		j := strings.Index(path[i:], "}")
		name := path[i+1 : i+j]
		v, ok := in[name].(string)
		if !ok || v == "" {
			return "", nil, fmt.Errorf("%s is required", name)
		}
		path = path[:i] + url.PathEscape(v) + path[i+j+1:]
		used[name] = true
	}
	rest := map[string]interface{}{}
	for k, v := range in {
		if !used[k] {
			rest[k] = v
		}
	}
	if op.Method != "GET" {
		if len(rest) == 0 {
			return path, nil, nil
		}
		return path, rest, nil
	}
	if len(rest) > 0 {
		q := url.Values{}
		keys := make([]string, 0, len(rest))
		for k := range rest {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			switch v := rest[k].(type) {
			case string:
				q.Set(k, v)
			case int:
				q.Set(k, strconv.Itoa(v))
			case bool:
				if v {
					q.Set(k, "1")
				} else {
					q.Set(k, "0")
				}
			default:
				return "", nil, fmt.Errorf("%s cannot be part of an address", k)
			}
		}
		path += "?" + q.Encode()
	}
	return path, nil, nil
}

// c6Fill puts the values of a command into a sentence: "{name}" is the value name.
func c6Fill(text string, in map[string]interface{}) string {
	for k, v := range in {
		var s string
		switch t := v.(type) {
		case string:
			s = t
		case int:
			s = strconv.Itoa(t)
		case []string:
			s = strings.Join(t, ", ")
		case bool:
			s = "off"
			if t {
				s = "on"
			}
		default:
			continue
		}
		text = strings.ReplaceAll(text, "{"+k+"}", s)
	}
	return text
}

// c6Secrets asks for what is never an argument — a relay's password, a
// token — or reads it from standard input when its flag says so. It goes in
// the body of the request and nowhere else: not in the shell's history, not
// in the list of processes.
func c6Secrets(op c6Op, cmd *cobra.Command, in map[string]interface{}, stdin io.Reader) error {
	for _, a := range op.Args {
		if a.Kind != c6Secret {
			continue
		}
		var value string
		if fromStdin, _ := cmd.Flags().GetBool(a.Flag); fromStdin {
			line, err := bufio.NewReader(io.LimitReader(stdin, 4096)).ReadString('\n')
			if err != nil && line == "" {
				return fmt.Errorf("nothing on standard input for %s", a.Name)
			}
			value = strings.TrimRight(line, "\r\n")
		} else {
			if !stdinIsTerminal() {
				return fmt.Errorf("%s is asked for, never given as an argument: run this from a terminal, or pass it on standard input with --%s", a.Name, a.Flag)
			}
			value = output.ReadSecret(c6Fill(a.Help, in) + ": ")
		}
		if err := c6CheckWord(c6Arg{Name: a.Name, Re: a.Re, Not: a.Not, Is: a.Is}, value); err != nil {
			return fmt.Errorf("%s is %s", a.Name, a.Is)
		}
		in[a.Name] = value
	}
	return nil
}

// c6Run runs an operation.
func c6Run(op c6Op, cmd *cobra.Command, words []string) error {
	in, err := c6Collect(op, cmd, words, os.Stdin)
	if err != nil {
		output.Error("%s", err)
		return err
	}
	if op.Confirm != "" {
		if yes, _ := cmd.Flags().GetBool("yes"); !yes {
			if !stdinIsTerminal() {
				err := fmt.Errorf("%s — pass --yes to go ahead", c6Fill(op.Confirm, in))
				output.Error("%s", err)
				return err
			}
			if !output.Confirm(c6Fill(op.Confirm, in) + " Continue?") {
				output.Info("Left as it is")
				return nil
			}
		}
	}
	if err := c6Secrets(op, cmd, in, os.Stdin); err != nil {
		output.Error("%s", err)
		return err
	}
	path, body, err := c6Request(op, in)
	if err != nil {
		output.Error("%s", err)
		return err
	}
	client, err := mustClient()
	if err != nil {
		return err
	}

	if op.Job {
		if op.Doing != "" && !jsonFlag {
			output.Info("%s", c6Fill(op.Doing, in))
		}
		wait := op.Wait
		if wait == 0 {
			wait = api.JobWait
		}
		var payload interface{}
		if body != nil {
			payload = body
		}
		job, err := client.DoAsyncAndWaitResultFor(op.Method, path, payload, wait)
		if err != nil {
			output.Error("Failed: %s", featureErrorHint(err, cipi6MinAPI, op.Ability))
			return err
		}
		if jsonFlag {
			output.PrintJSON(job)
			return nil
		}
		// The server's CLI says what it did, in its own words; when it says
		// nothing, this does.
		if job != nil && len(cliOutputLines(job.Output)) > 0 {
			printCLIOutput(job.Output)
		} else if op.Done != "" {
			output.Success("%s", c6Fill(op.Done, in))
		} else {
			output.Success("Done")
		}
		return nil
	}

	var result struct {
		Data json.RawMessage `json:"data"`
	}
	var payload interface{}
	if body != nil {
		payload = body
	}
	switch op.Method {
	case "GET":
		err = client.Get(path, &result)
	case "POST":
		err = client.Post(path, payload, &result)
	case "PUT":
		err = client.Put(path, payload, &result)
	case "DELETE":
		err = client.Delete(path, payload, &result)
	default:
		err = fmt.Errorf("unsupported method %s", op.Method)
	}
	if err != nil {
		output.Error("Failed: %s", featureErrorHint(err, cipi6MinAPI, op.Ability))
		return err
	}
	var data interface{}
	if len(result.Data) > 0 {
		dec := json.NewDecoder(strings.NewReader(string(result.Data)))
		dec.UseNumber()
		if err := dec.Decode(&data); err != nil {
			output.Error("The answer could not be read: %v", err)
			return err
		}
	}
	if jsonFlag {
		output.PrintJSON(map[string]interface{}{"data": data})
		return nil
	}
	if op.Text {
		if m, ok := data.(map[string]interface{}); ok {
			if text, _ := m["output"].(string); strings.TrimSpace(text) != "" {
				if file, _ := cmd.Flags().GetString("out"); op.Out && file != "" {
					if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
						output.Error("%s could not be written: %v", file, err)
						return err
					}
					output.Success("Written to %s", file)
					return nil
				}
				if op.Out {
					fmt.Println(text)
					return nil
				}
				printCLIOutput(text)
				return nil
			}
		}
		if op.Done != "" {
			output.Success("%s", c6Fill(op.Done, in))
		} else {
			output.Success("Done")
		}
		return nil
	}
	if op.Render != nil {
		op.Render(data, in)
		return nil
	}
	c6Print(data)
	return nil
}

// c6Command makes the cobra command of an operation.
func c6Command(op c6Op) *cobra.Command {
	min, max := op.positionals()
	whenAt := -1
	if op.Without != nil {
		n := 0
		for _, a := range op.Args {
			if a.Flag != "" || a.Kind == c6Secret {
				continue
			}
			if a.Name == op.When {
				whenAt = n
			}
			n++
		}
	}
	long := op.Long
	if long == "" {
		long = op.Short
	}
	long += fmt.Sprintf("\n\nCipi 6.0.0+, cipi/api %s+. Ability: %s.", cipi6MinAPI, op.Ability)
	if op.Job {
		long += " Runs as a job on the server: this command waits for it."
	}
	c := &cobra.Command{
		Use:     op.c6Use(),
		Aliases: op.Aliases,
		Short:   op.Short,
		Long:    long,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) < min || (max >= 0 && len(args) > max) {
				return fmt.Errorf("usage: cipi-cli %s %s", op.Group, op.c6Use())
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			// A positional left out: the operation that reads what the full one sets.
			if op.Without != nil && len(args) < whenAt+1 {
				return c6Run(*op.Without, cmd, args)
			}
			return c6Run(op, cmd, args)
		},
	}
	for _, a := range op.Args {
		switch {
		case a.Kind == c6Secret:
			c.Flags().Bool(a.Flag, false, "Read "+a.Name+" from standard input instead of asking for it")
		case a.Flag == "":
		case a.Kind == c6Bool:
			c.Flags().Bool(a.Flag, false, a.Help)
		case a.Kind == c6Pairs:
			c.Flags().StringArray(a.Flag, nil, a.Help)
		default:
			help := a.Help
			if a.Kind == c6Int && help != "" {
				help += fmt.Sprintf(" (%d to %d)", a.Min, a.Max)
			}
			c.Flags().String(a.Flag, "", help)
		}
	}
	if op.Confirm != "" {
		c.Flags().BoolP("yes", "y", false, "Do not ask for confirmation")
	}
	if op.Out {
		c.Flags().String("out", "", "Write it to this file instead of the terminal")
	}
	return c
}

// ── what an answer looks like when nothing more specific is known ──

// c6Label turns a field's name into words: sent_today → Sent today.
func c6Label(key string) string {
	s := strings.ReplaceAll(key, "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// c6Scalar says a value in a few characters; ok is false for what needs
// lines of its own (an object, a list of objects).
func c6Scalar(v interface{}) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "—", true
	case string:
		if t == "" {
			return "—", true
		}
		return t, true
	case bool:
		if t {
			return "yes", true
		}
		return "no", true
	case json.Number:
		return t.String(), true
	case float64:
		return formatFieldValue(t), true
	case int:
		return strconv.Itoa(t), true
	case []interface{}:
		if len(t) == 0 {
			return "—", true
		}
		parts := make([]string, 0, len(t))
		for _, item := range t {
			s, ok := c6Scalar(item)
			if !ok {
				return "", false
			}
			if _, isList := item.([]interface{}); isList {
				return "", false
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, ", "), true
	}
	return "", false
}

// c6Compact says anything on one line: for a cell of a table.
func c6Compact(v interface{}) string {
	if s, ok := c6Scalar(v); ok {
		return s
	}
	switch t := v.(type) {
	case map[string]interface{}:
		keys := c6Keys(t)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			if t[k] == nil {
				continue
			}
			parts = append(parts, k+": "+c6Compact(t[k]))
		}
		return strings.Join(parts, ", ")
	case []interface{}:
		return fmt.Sprintf("%d", len(t))
	}
	return fmt.Sprintf("%v", v)
}

func c6Keys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// c6Rows reads a list of objects, or nil when it is not one.
func c6Rows(v interface{}) []map[string]interface{} {
	list, ok := v.([]interface{})
	if !ok || len(list) == 0 {
		return nil
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]interface{})
		if !ok {
			return nil
		}
		rows = append(rows, m)
	}
	return rows
}

// c6Table prints a list of objects: a column for each field, in the order
// given first and by name after.
func c6Table(rows []map[string]interface{}, first ...string) {
	seen := map[string]bool{}
	var cols []string
	for _, k := range first {
		for _, r := range rows {
			if _, has := r[k]; has && !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	var rest []string
	for _, r := range rows {
		for k := range r {
			if !seen[k] {
				seen[k] = true
				rest = append(rest, k)
			}
		}
	}
	sort.Strings(rest)
	cols = append(cols, rest...)
	headers := make([]string, len(cols))
	for i, c := range cols {
		headers[i] = strings.ToUpper(strings.ReplaceAll(c, "_", " "))
	}
	t := output.NewTable(headers...)
	for _, r := range rows {
		vals := make([]string, len(cols))
		for i, c := range cols {
			cell := c6Compact(r[c])
			if len([]rune(cell)) > 70 {
				cell = string([]rune(cell)[:69]) + "…"
			}
			if c == "status" || c == "state" {
				cell = colorStatus(cell)
			}
			vals[i] = cell
		}
		t.Row(vals...)
	}
	t.Flush()
}

// c6Print prints an answer: its plain fields as lines, its objects under
// their name, its lists of objects as tables.
func c6Print(data interface{}) {
	switch t := data.(type) {
	case nil:
		output.Success("Done")
	case map[string]interface{}:
		if len(t) == 0 {
			output.Warn("Nothing to show")
			return
		}
		fmt.Println()
		c6PrintMap(t, "  ")
		fmt.Println()
	case []interface{}:
		if rows := c6Rows(t); rows != nil {
			fmt.Println()
			c6Table(rows, "name", "app", "id", "domain")
			fmt.Println()
			return
		}
		if s, ok := c6Scalar(t); ok {
			fmt.Printf("  %s\n", s)
			return
		}
		output.PrintJSON(data)
	default:
		s, _ := c6Scalar(t)
		fmt.Printf("  %s\n", s)
	}
}

func c6PrintMap(m map[string]interface{}, indent string) {
	keys := c6Keys(m)
	width := 0
	var later []string
	for _, k := range keys {
		if _, ok := c6Scalar(m[k]); ok {
			if n := len(c6Label(k)); n > width {
				width = n
			}
		} else {
			later = append(later, k)
		}
	}
	for _, k := range keys {
		if s, ok := c6Scalar(m[k]); ok {
			if k == "status" || k == "state" || k == "health" {
				s = colorStatus(s)
			}
			fmt.Printf("%s%-*s  %s\n", indent, width, c6Label(k), s)
		}
	}
	for _, k := range later {
		fmt.Printf("\n%s%s\n", indent, output.Bold.Sprint(c6Label(k)))
		switch v := m[k].(type) {
		case map[string]interface{}:
			if len(indent) >= 6 {
				fmt.Printf("%s  %s\n", indent, c6Compact(v))
				continue
			}
			c6PrintMap(v, indent+"  ")
		case []interface{}:
			if rows := c6Rows(v); rows != nil {
				c6Table(rows, "name", "app", "id", "domain", "path", "address")
				continue
			}
			for _, item := range v {
				fmt.Printf("%s  %s\n", indent, c6Compact(item))
			}
		}
	}
}

// c6Register makes the commands of Cipi 6: a command for each group, under
// the root or under a command that is there already, and every operation of
// the table under its group. A group called with no verb runs its Bare
// operation: "cipi-cli shield" lists, "cipi-cli mailer" says how it is.
func c6Register(root *cobra.Command, existing map[string]*cobra.Command) {
	groups := map[string]*cobra.Command{}
	for name, c := range existing {
		groups[name] = c
	}
	bare := map[string]c6Op{}
	for _, op := range cipi6Ops {
		if op.Bare {
			bare[op.Group] = op
		}
	}
	for _, g := range cipi6Groups {
		g := g
		c := &cobra.Command{Use: g.Use, Short: g.Short, Long: g.Long, Aliases: g.Aliases}
		if c.Long == "" {
			c.Long = g.Short
		}
		c.Long += fmt.Sprintf("\n\nCipi 6.0.0+, cipi/api %s+.", cipi6MinAPI)
		if op, ok := bare[g.Name]; ok {
			op := op
			c.Args = cobra.NoArgs
			c.RunE = func(cmd *cobra.Command, args []string) error { return c6Run(op, cmd, nil) }
			for _, a := range op.Args {
				if a.Flag != "" && a.Kind != c6Bool && a.Kind != c6Secret && a.Kind != c6Pairs {
					c.Flags().String(a.Flag, "", a.Help)
				}
			}
		}
		groups[g.Name] = c
		switch {
		case g.Parent == "":
			root.AddCommand(c)
		case groups[g.Parent] != nil:
			groups[g.Parent].AddCommand(c)
		default:
			panic("cipi6: no command " + g.Parent + " for " + g.Name)
		}
	}
	for _, op := range cipi6Ops {
		parent := groups[op.Group]
		if parent == nil {
			panic("cipi6: no command for the group " + op.Group)
		}
		parent.AddCommand(c6Command(op))
	}
}

func init() {
	c6Register(rootCmd, map[string]*cobra.Command{"dbCmd": dbCmd, "cacheCmd": cacheCmd, "cache": cacheCmd})
	if b := c6Find(rootCmd, "balancer"); b != nil {
		b.AddCommand(balancerDeployCmd)
	}
}

// c6Find finds a command of the root by its name.
func c6Find(root *cobra.Command, name string) *cobra.Command {
	for _, c := range root.Commands() {
		if c.Name() == name {
			return c
		}
	}
	return nil
}
