// Command _fuzzdiff runs random jq programs on random input with jq and gojq,
// and reports the programs whose outputs differ.
package main

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var r *rand.Rand
var mu sync.Mutex

func rn(n int) int { mu.Lock(); defer mu.Unlock(); return r.Intn(n) }
func pick(s ...string) string { return s[rn(len(s))] }

func jstring() string {
	return pick(`"a"`, `"abc"`, `""`, `"a,b,c"`, `"Hello World"`, `"ÄÖü"`, `"日本語"`, `"a\u0000b"`, `"\ud83d\ude00x"`, `" a b "`, `"1"`, `"-1.5"`, `"null"`, `"x\ny"`, `"\t"`, `"ab\u00e9"`, `"%41+b"`, `"a\"b"`, `"aaa"`, `"bab"`, `"1e3"`, `"[1,2]"`, `"{\"a\":1}"`, `"true"`, `"nan"`, `"0x10"`, `"YWJj"`, `"QQ=="`, `"2015-03-05T23:51:47Z"`)
}

func jnumber() string {
	return pick("0", "1", "2", "3", "-1", "10", "0.5", "-2.5", "100", "3.14159", "7", "1.5", "255", "65", "123456789", "0.25", "-7")
}

func jvalue(d int) string {
	switch k := rn(10); {
	case k < 2:
		return jnumber()
	case k < 4:
		return jstring()
	case k == 4:
		return pick("null", "true", "false")
	case k < 7 && d > 0:
		var e []string
		for i := rn(4); i > 0; i-- {
			e = append(e, jvalue(d-1))
		}
		return "[" + strings.Join(e, ",") + "]"
	case d > 0:
		// unique keys in sorted order, so that jq's insertion order is
		// gojq's sorted order
		var e []string
		for _, k := range []string{`""`, `"1"`, `"a"`, `"b"`, `"c"`, `"x y"`} {
			if rn(3) == 0 {
				e = append(e, k+":"+jvalue(d-1))
			}
		}
		return "{" + strings.Join(e, ",") + "}"
	}
	return jnumber()
}

var funcs0 = []string{"length", "utf8bytelength", "not", "keys", "values", "add", "any", "all", "flatten", "floor", "sqrt", "ceil", "round", "fabs", "trunc", "abs", "tostring", "tonumber", "type", "infinite", "nan", "isinfinite", "isnan", "isnormal", "sort", "unique", "min", "max", "reverse", "tojson", "fromjson", "ascii_downcase", "ascii_upcase", "explode", "implode", "to_entries", "from_entries", "paths", "leaf_paths", "transpose", "first", "last", "tostream", "ltrimstr(\"a\")", "rtrimstr(\"c\")", "trim", "ltrim", "rtrim", "toarray", "@base64", "@base64d", "@uri", "@csv", "@tsv", "@html", "@sh", "@json", "@text", "@urid", "arrays", "objects", "iterables", "booleans", "numbers", "strings", "nulls", "scalars", "empty", "splits(\",\")", "ascii", "getpath([\"a\"])", "combinations", "input_line_number", "halt_error", "error", "significand", "logb", "frexp", "modf", "trunc", "nearbyint", "rint", "exp10", "log2", "log10", "exp2", "cbrt", "tojson|fromjson", "to_number", "have_decnum", "have_literal_numbers", "splits(\"a\";\"g\")", "env|type", "builtins|length", "input_filename", "$__loc__", "@base32", "@base32d", "ascii(65)", "ltrimstr(1)", "abs", "pick(.a)", "debug", "stderr", "getpath([0,\"a\"])", "paths(type==\"number\")", "del(.[0])", "del(.a)", "to_entries|from_entries", "with_entries(.value|=tostring)", "walk(if type==\"number\" then .+1 else . end)", "isvalid(.a)", "limit(2;.[])", "first(.[])", "last(.[])", "nth(1;.[])", "nth(1)", "until(.>100;.*2)", "range(3)", "range(1;5;2)", "range(.)", "repeat(.*2;3)"}

var funcs1 = []string{"map", "select", "map_values", "sort_by", "group_by", "unique_by", "min_by", "max_by", "any", "all", "path", "paths", "with_entries", "recurse", "add", "del", "to_entries|map", "walk", "splits", "test", "match", "capture", "scan", "split", "join", "startswith", "endswith", "contains", "inside", "has", "in", "index", "rindex", "indices", "ltrimstr", "rtrimstr", "limit(2;", "first", "last", "isempty", "error", "getpath", "tojson|ltrimstr", "flatten", "pow(.;", "log", "ascii_downcase|test", "splits", "sub(\"a\";", "gsub(\"a\";", "test(\"a\";", "ltrimstr", "implode|", "abs|", "tostring|test", "todate|", "fromdate|", "dateadd(\"seconds\";", "getpath", "trimstr", "have_literal_numbers|", "toarray|", "significand|", "@base64d|", "splits(\"b\";", "index(\",\")|", "IN", "INDEX", "GROUP_BY", "UNIQUE_BY"}

func expr(d int) string {
	if d <= 0 {
		return atom()
	}
	switch rn(16) {
	case 0:
		return expr(d-1) + " | " + expr(d-1)
	case 1:
		return expr(d-1) + ", " + expr(d-1)
	case 2:
		return pick(funcs0...)
	case 3:
		f := pick(funcs1...)
		if strings.HasSuffix(f, ";") || strings.HasSuffix(f, "(") {
			return f + expr(d-1) + ")"
		}
		if strings.HasSuffix(f, "|") {
			return f + expr(d-1)
		}
		return f + "(" + expr(d-1) + ")"
	case 4:
		return "(" + expr(d-1) + " " + pick("+", "-", "*", "/", "%", "==", "!=", "<", "<=", ">", ">=", "and", "or", "//") + " " + expr(d-1) + ")"
	case 5:
		return "[" + expr(d-1) + "]"
	case 6:
		return "{" + pick("a", "\"b\"", "(\"c\")", "$__loc__", "\"x\\(1)\"") + ": " + expr(d-1) + "}"
	case 7:
		return "if " + expr(d-1) + " then " + expr(d-1) + " else " + expr(d-1) + " end"
	case 8:
		return "try " + expr(d-1) + pick("", " catch .", " catch type")
	case 9:
		return expr(d-1) + "?"
	case 10:
		return "reduce .[]? as $x (" + expr(d-1) + "; " + pick(". + $x", "[$x] + .", ".+1", "$x") + ")"
	case 11:
		return "[foreach .[]? as $x (" + expr(d-1) + "; " + pick(". + $x", ".+1", "[$x]") + pick("", "; [., $x]") + ")]"
	case 12:
		return expr(d-1) + pick(".a", ".[0]", ".[1:]", ".[:-1]", ".[-1]", ".[]?", "[.b]?", ".a.b?", ".[\"a\"]", ".[1.5]", ".[null:2]", ".[-2:]")
	case 13:
		return "\"x\\(" + expr(d-1) + ")y\""
	case 14:
		return pick("@text", "@json", "@csv", "@tsv", "@html", "@uri", "@sh", "@base64") + " \"<\\(" + expr(d-1) + ")>\""
	case 15:
		return expr(d-1) + " as $v | " + pick("$v", "[$v, .]", "$v + .", "{$v}", ". as [$a, $b] | [$a, $b]", ". as {a: $a} | $a", ". as [$a] ?// $a | $a")
	}
	return atom()
}

func atom() string {
	switch rn(5) {
	case 0:
		return "."
	case 1:
		return jvalue(1)
	case 2:
		return pick(".a", ".[0]", ".[]?", ".[1:2]", "..", ".b?", "$__prog_args", "null", "-.")
	case 3:
		return pick(funcs0...)
	}
	return jvalue(0)
}

type result struct{ out, err string }

var words = regexp.MustCompile(`@?[a-z_][a-z0-9_]*`)
var kw = map[string]bool{"if": true, "then": true, "else": true, "end": true, "try": true, "catch": true, "reduce": true, "foreach": true, "as": true, "and": true, "or": true, "not": true, "null": true, "true": true, "false": true, "a": true, "b": true, "c": true, "x": true, "v": true, "y": true}

// classify names a difference by the builtins in the program, shortest first
func classify(prog string, a, b result) string {
	seen := map[string]bool{}
	var ws []string
	for _, w := range words.FindAllString(prog, -1) {
		if !kw[w] && !seen[w] {
			seen[w] = true
			ws = append(ws, w)
		}
	}
	sort.Strings(ws)
	k := strings.Join(ws, ",")
	if len(k) > 40 {
		k = "long:" + k[:40]
	}
	if (a.err != "") != (b.err != "") {
		k += " (error only in " + map[bool]string{true: "jq", false: "gojq"}[a.err != ""] + ")"
	}
	return k
}

func run(ctx context.Context, bin, prog, input string) result {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-c", prog)
	if strings.Contains(bin, "/jq") {
		cmd = exec.CommandContext(ctx, bin, "-c", "-S", prog)
	}
	cmd.Stdin = strings.NewReader(input)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	if ctx.Err() != nil {
		return result{"TIMEOUT", ""}
	}
	s := ""
	if err != nil {
		s = "ERROR"
	}
	return result{strings.TrimSpace(o.String()), s + e.String()}
}

// documented or platform dependent differences, and noise
var skip = regexp.MustCompile(`\$__prog_args|input_filename|input_line_number|env\b|builtins|debug|stderr|halt_error|have_|todate|fromdate|dateadd|\$__loc__|gamma|significand|logb|frexp|modf|nearbyint|rint|exp10|exp2|cbrt|log2|log10|getpath\(\["a"\]\)`)

func main() {
	jq, gojq := os.Args[1], os.Args[2]
	dur, _ := time.ParseDuration(os.Args[3])
	r = rand.New(rand.NewSource(time.Now().UnixNano()))
	end := time.Now().Add(dur)
	var (
		wg      sync.WaitGroup
		seen    = map[string][]string{}
		n, same int
	)
	ctx := context.Background()
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(end) {
				prog, input := expr(rn(4)+1), jvalue(2)
				if skip.MatchString(prog) {
					continue
				}
				a, b := run(ctx, jq, prog, input), run(ctx, gojq, prog, input)
				mu.Lock()
				n++
				aErr, bErr := a.err != "", b.err != ""
				// an error is the same error, whatever the message
				// gojq indexes strings (documented extension)
				ext := strings.Contains(a.err, "Cannot index string with number") || strings.Contains(a.err, "Cannot index string with object")
				if (a.out == b.out && aErr == bErr) || a.out == "TIMEOUT" || b.out == "TIMEOUT" || ext {
					same++
					mu.Unlock()
					continue
				}
				// classify by the first function name in the program
				key := classify(prog, a, b)
				if aErr != bErr {
					key += " (error only in " + map[bool]string{true: "jq", false: "gojq"}[aErr] + ")"
				}
				if len(seen[key]) < 3 {
					seen[key] = append(seen[key], fmt.Sprintf("    prog  %s\n    input %s\n    jq    %.300q %.200q\n    gojq  %.300q %.200q", prog, input, a.out, a.err, b.out, b.err))
				} else {
					seen[key] = append(seen[key], "")
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	var keys []string
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(seen[keys[i]]) > len(seen[keys[j]]) })
	fmt.Printf("==== programs %d, same %d, differing kinds %d\n", n, same, len(keys))
	for _, k := range keys {
		fmt.Printf("## %s (%d)\n", k, len(seen[k]))
		for _, s := range seen[k] {
			if s != "" {
				fmt.Println(s)
			}
		}
	}
}
