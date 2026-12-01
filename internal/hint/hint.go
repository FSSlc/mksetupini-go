// Package hint parses Cygwin .hint files (port of calm/hint.py).
package hint

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/liuchang/mksetupini-go/internal/pystr"
)

// Kind of hint file.
type Kind int

const (
	PVR Kind = iota
	Override
	SPVR
	None Kind = -1
)

type keyType int

const (
	multilineval keyType = iota
	val
	optval
	noval
)

var commonKeys = map[string]keyType{
	"ldesc":         multilineval,
	"category":      val,
	"sdesc":         val,
	"test":          noval,
	"version":       val,
	"epoch":         val,
	"disable-check": val,
	"notes":         val,
}

var hintKeys = map[Kind]map[string]keyType{}

func init() {
	pvr := map[string]keyType{}
	spvr := map[string]keyType{}
	for k, v := range commonKeys {
		pvr[k] = v
		spvr[k] = v
	}
	for k, v := range map[string]keyType{
		"message":         multilineval,
		"external-source": val,
		"requires":        optval,
		"obsoletes":       optval,
		"provides":        val,
		"conflicts":       val,
	} {
		pvr[k] = v
	}
	for k, v := range map[string]keyType{
		"skip":          noval,
		"homepage":      val,
		"build-depends": optval,
		"license":       val,
	} {
		spvr[k] = v
	}
	hintKeys[PVR] = pvr
	hintKeys[SPVR] = spvr
	hintKeys[Override] = map[string]keyType{
		"keep":                 val,
		"keep-count":           val,
		"keep-count-test":      val,
		"keep-days":            val,
		"keep-superseded-test": noval,
		"disable-check":        val,
		"replace-versions":     val,
	}
}

// Categories lists the valid categories.
var Categories = []string{
	"accessibility", "admin", "archive", "audio", "base", "comm", "database",
	"debug", "devel", "doc", "editors", "fonts", "games", "gnome", "graphics",
	"interpreters", "kde", "libs", "lua", "lxde", "mail", "mate", "math", "net",
	"ocaml", "office", "perl", "php", "publishing", "python", "ruby", "scheme",
	"science", "security", "shells", "source", "sugar", "system", "tcl", "text",
	"utils", "video", "virtual", "web", "x11", "xfce", "_obsolete",
}

func isCategory(c string) bool {
	for _, x := range Categories {
		if x == c {
			return true
		}
	}
	return false
}

// Hints is an ordered set of key/value hints. Values are either strings or,
// after list conversion, string lists.
type Hints struct {
	order []string
	str   map[string]string
	list  map[string][]string
}

// NewHints returns an empty Hints.
func NewHints() *Hints {
	return &Hints{str: map[string]string{}, list: map[string][]string{}}
}

func (h *Hints) touch(k string) {
	if !h.Has(k) {
		h.order = append(h.order, k)
	}
}

// Has reports whether key k is present.
func (h *Hints) Has(k string) bool {
	if h == nil {
		return false
	}
	if _, ok := h.str[k]; ok {
		return true
	}
	_, ok := h.list[k]
	return ok
}

// Str returns the string value of k ("" when absent or a list).
func (h *Hints) Str(k string) string {
	if h == nil {
		return ""
	}
	return h.str[k]
}

// List returns the list value of k (nil when absent).
func (h *Hints) List(k string) []string {
	if h == nil {
		return nil
	}
	return h.list[k]
}

// IsList reports whether k holds a list.
func (h *Hints) IsList(k string) bool {
	if h == nil {
		return false
	}
	_, ok := h.list[k]
	return ok
}

// SetStr sets a string value.
func (h *Hints) SetStr(k, v string) {
	h.touch(k)
	delete(h.list, k)
	h.str[k] = v
}

// SetList sets a list value.
func (h *Hints) SetList(k string, v []string) {
	h.touch(k)
	delete(h.str, k)
	if v == nil {
		v = []string{}
	}
	h.list[k] = v
}

// Delete removes k.
func (h *Hints) Delete(k string) {
	if !h.Has(k) {
		return
	}
	delete(h.str, k)
	delete(h.list, k)
	for i, x := range h.order {
		if x == k {
			h.order = append(h.order[:i], h.order[i+1:]...)
			break
		}
	}
}

// Len is the number of keys.
func (h *Hints) Len() int { return len(h.order) }

// Keys in insertion order.
func (h *Hints) Keys() []string { return append([]string(nil), h.order...) }

// ListContains reports whether the list value of k contains s.
func (h *Hints) ListContains(k, s string) bool {
	for _, x := range h.List(k) {
		if x == s {
			return true
		}
	}
	return false
}

type item struct {
	line int
	text string
	err  string
}

// itemLexer is a port of calm's item_lexer: it handles multi-line quoted
// values (terminated only by a quote at the end of a line).
func itemLexer(c string) []item {
	var out []item
	lines := pystr.SplitLines(c)
	i := -1
	for i < len(lines)-1 {
		i++
		o := lines[i]
		if strings.HasPrefix(o, "#") {
			continue
		}
		o = pystr.Strip(o)
		if o == "" {
			continue
		}
		if strings.Count(o, `"`) == 2 {
			out = append(out, item{i, o, ""})
			continue
		}
		if strings.Contains(o, `"`) {
			terminated := false
			for i < len(lines)-1 {
				i++
				o = o + "\n" + pystr.RStrip(lines[i])
				if strings.HasSuffix(o, `"`) {
					out = append(out, item{i, o, ""})
					terminated = true
					break
				}
			}
			if !terminated {
				out = append(out, item{i, o, "unterminated quote"})
			}
			continue
		}
		out = append(out, item{i, o, ""})
	}
	return out
}

func splitTrimSortJoin(h string, sep *string, join string) string {
	var parts []string
	if sep == nil {
		parts = pystr.Split(h)
	} else {
		for _, s := range strings.Split(h, *sep) {
			parts = append(parts, pystr.Strip(s))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, join)
}

var words = [][2]string{
	{" accomodates ", " accommodates "},
	{" consistant ", " consistent "},
	{" examing ", " examining "},
	{" extremly ", " extremely "},
	{" interm ", " interim "},
	{" immitation ", " imitation "},
	{" nlike ", " Unlike "},
	{" procesors ", " processors "},
	{" utilitzed ", " utilized "},
	{" utilties ", " utilities "},
}

// Typofix fixes common typos in sdesc/ldesc.
func Typofix(v string) (string, []string) {
	var msg []string
	for _, w := range words {
		if strings.Contains(v, w[0]) {
			v = strings.ReplaceAll(v, w[0], w[1])
			msg = append(msg, fmt.Sprintf("%s -> %s", strings.TrimSpace(w[0]), strings.TrimSpace(w[1])))
		}
	}
	return v, msg
}

var (
	keyValRe      = regexp.MustCompile(`(?s)^([^:` + pystr.ReSpace + `]+):[` + pystr.ReSpace + `]*(.*)$`)
	sdescDotRe    = regexp.MustCompile(`\."$`)
	messageRe     = regexp.MustCompile(pystr.Re(`^(\S+)\s+(\S)`))
	quotedSpaceRe = regexp.MustCompile(`^"[ \t]+`)
)

// Result of parsing a hint file.
type Result struct {
	Hints    *Hints
	Errors   []string
	Warnings []string
}

// ParseFile parses the file fn as a hint file of the given kind.
func ParseFile(fn string, kind Kind, strict bool) (*Result, error) {
	data, err := os.ReadFile(fn)
	if err != nil {
		return nil, err
	}
	return Parse(data, kind, strict), nil
}

// Parse parses hint file content.
func Parse(data []byte, kind Kind, strict bool) *Result {
	hints := NewHints()
	var errors, warnings []string
	errorf := func(f string, a ...any) { errors = append(errors, fmt.Sprintf(f, a...)) }
	warnf := func(f string, a ...any) { warnings = append(warnings, fmt.Sprintf(f, a...)) }

	if !utf8.Valid(data) {
		errorf("invalid UTF-8")
		return &Result{hints, errors, warnings}
	}
	c := string(data)

	for _, it := range itemLexer(c) {
		if it.err != "" {
			errorf("%s at line %d", it.err, it.line)
		}
		n := strings.Count(it.text, `"`)
		if n != 0 && n != 2 {
			errorf("double-quote within double-quotes at line %d (hint files have no escape character)", it.line)
		}

		m := keyValRe.FindStringSubmatch(it.text)
		if m == nil {
			errorf("unknown construct '%s' at line %d", it.text, it.line)
			continue
		}
		key, value := m[1], m[2]

		if kind != None {
			vt, ok := hintKeys[kind][key]
			if !ok {
				errorf("unknown key %s at line %d", key, it.line)
				continue
			}
			if hints.Has(key) {
				errorf("duplicate key %s", key)
			}
			if vt == val && value == "" {
				errorf("%s has empty value", key)
			}
			if vt == noval && value != "" {
				errorf("%s has non-empty value '%s'", key, value)
			}
			if vt != multilineval && len(pystr.SplitLines(value)) > 1 {
				errorf("key %s has multi-line value", key)
			}
		}

		if key == "category" {
			for _, cat := range pystr.Split(value) {
				if !isCategory(strings.ToLower(cat)) {
					errorf("unknown category '%s'", cat)
				}
			}
		}

		if key == "sdesc" || key == "ldesc" {
			if !(strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`)) {
				errorf("%s value '%s' should be quoted", key, value)
			}
			var msg []string
			value, msg = Typofix(value)
			if len(msg) > 0 {
				warnf("%s in %s", strings.Join(msg, ","), key)
			}
		}

		if key == "sdesc" {
			if sdescDotRe.MatchString(value) {
				warnf("sdesc ends with '.', fixing")
				value = sdescDotRe.ReplaceAllString(value, `"`)
			}
			if strings.Contains(value, "  ") {
				warnf("sdesc contains '  ', fixing")
				value = strings.ReplaceAll(value, "  ", " ")
			}
		}

		if key == "message" {
			if !messageRe.MatchString(value) {
				errorf("message value must have id and text")
			}
		}

		// NOTE: calm validates 'license' as an SPDX expression when the
		// optional license_expression module is installed. That check is
		// not carried over (it never affects setup.ini contents).

		if quotedSpaceRe.MatchString(value) {
			warnf("value for key %s starts with quoted whitespace", key)
		}

		hints.SetStr(key, value)
	}

	if hints.Has("skip") && hints.Len() == 1 {
		errorf("hint only contains skip: key, please update to cygport >= 0.22.0")
	}

	if kind == PVR || kind == SPVR {
		mandatory := []string{"category", "sdesc"}
		if kind == SPVR && strict {
			mandatory = append(mandatory, "homepage")
		}
		for _, k := range mandatory {
			if !hints.Has(k) {
				errorf("required key '%s' missing", k)
			}
		}
		if kind == SPVR && strict && !hints.Has("license") {
			warnf("key '%s' missing", "license")
		}
	}

	if hints.Has("ldesc") {
		// (calm would crash here with a KeyError if sdesc is missing; that
		// case is already reported as an error above)
		if pystr.Len(hints.Str("sdesc")) > 2*pystr.Len(hints.Str("ldesc")) {
			warnf("sdesc is much longer than ldesc")
		}
	}

	comma := ","
	for _, k := range []string{"build-depends", "obsoletes"} {
		if hints.Has(k) {
			v := hints.Str(k)
			if strings.Contains(v, ",") {
				hints.SetStr(k, splitTrimSortJoin(v, &comma, ", "))
			} else {
				hints.SetStr(k, splitTrimSortJoin(v, nil, ", "))
			}
		}
	}
	if hints.Has("replace-versions") {
		hints.SetStr("replace-versions", splitTrimSortJoin(hints.Str("replace-versions"), nil, " "))
	}

	return &Result{hints, errors, warnings}
}
