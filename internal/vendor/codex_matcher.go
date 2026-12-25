package vendor

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// codexMatcherEvents are the canonical events whose matcher Codex reads. It
// ignores one on before_prompt and on_stop, so nothing there can fail to parse.
var codexMatcherEvents = map[string]bool{
	"before_tool": true, "after_tool": true, "on_session_start": true, "on_session_end": true,
}

// validateCodexMatcher reports a matcher Codex cannot parse. Codex only warns
// about one, drops the hook and carries on, so ynh refuses it instead (#1305).
//
// Codex (codex-rs/hooks/src/engine/matcher.rs, rust-v0.177.1) takes "" and "*"
// as match-all, a matcher of ASCII letters, digits, "_" and "|" as exact names,
// and anything else as a Rust regex. Go's regexp cannot stand in for that
// check: each accepts syntax the other rejects (a{,5}, \Q...\E, a**, \u0041),
// so this parses the Rust syntax. It does not apply Rust's compiled size limit.
func validateCodexMatcher(m string) error {
	if m == "" || m == "*" {
		return nil
	}
	p := &rustRegex{src: m, unicode: true, names: map[string]bool{}}
	err := p.alternation()
	if err == nil && p.pos < len(p.src) {
		err = errors.New(`unopened ")"`)
	}
	if err != nil {
		return fmt.Errorf("at offset %d, %w", p.pos, err)
	}
	return nil
}

// codexMatcherError names the event and matcher validateCodexMatcher refused.
func codexMatcherError(event, matcher string, err error) string {
	return fmt.Sprintf("hook matcher %q on %s cannot be parsed by Codex, which would drop the hook and run without it: %v", matcher, event, err)
}

// rustRegex walks a pattern in the syntax of the Rust regex crate (1.12),
// keeping only what decides whether it parses.
type rustRegex struct {
	src     string
	pos     int
	verbose bool // the x flag: whitespace and # comments are skipped
	unicode bool // the u flag, on unless turned off
	depth   int
	names   map[string]bool
}

// rustRegexNestLimit is the Rust crate's default nesting limit.
const rustRegexNestLimit = 250

func (p *rustRegex) peek() rune {
	if p.pos >= len(p.src) {
		return -1
	}
	r, _ := utf8.DecodeRuneInString(p.src[p.pos:])
	return r
}

func (p *rustRegex) next() rune {
	if p.pos >= len(p.src) {
		return -1
	}
	r, n := utf8.DecodeRuneInString(p.src[p.pos:])
	p.pos += n
	return r
}

func (p *rustRegex) eat(prefix string) bool {
	if strings.HasPrefix(p.src[p.pos:], prefix) {
		p.pos += len(prefix)
		return true
	}
	return false
}

func (p *rustRegex) skipVerbose() {
	for p.verbose && p.pos < len(p.src) {
		switch r := p.peek(); {
		case unicode.IsSpace(r):
			p.next()
		case r == '#':
			for r := p.next(); r != -1 && r != '\n'; r = p.next() {
			}
		default:
			return
		}
	}
}

// alternation reads up to the end of the pattern or an unread ")".
func (p *rustRegex) alternation() error {
	repeatable := false // whether a repetition operator has something to repeat
	for {
		p.skipVerbose()
		switch p.peek() {
		case -1, ')':
			return nil
		case '|':
			p.next()
			repeatable = false
		case '(':
			group, err := p.group()
			if err != nil {
				return err
			}
			repeatable = group
		case '[':
			if err := p.class(); err != nil {
				return err
			}
			repeatable = true
		case '\\':
			if _, err := p.escape(false); err != nil {
				return err
			}
			repeatable = true
		case '*', '+', '?', '{':
			if !repeatable {
				return errors.New("a repetition operator has nothing to repeat")
			}
			if p.next() == '{' {
				if err := p.counted(); err != nil {
					return err
				}
			}
			p.skipVerbose()
			p.eat("?")
		case '.':
			if !p.unicode {
				return errors.New(`"." can match invalid UTF-8 with the u flag off`)
			}
			p.next()
			repeatable = true
		default:
			p.next()
			repeatable = true
		}
	}
}

// counted reads the rest of {m}, {m,} or {m,n}.
func (p *rustRegex) counted() error {
	number := func() (uint64, error) {
		for unicode.IsSpace(p.peek()) {
			p.next()
		}
		start := p.pos
		for p.peek() >= '0' && p.peek() <= '9' {
			p.next()
		}
		n, err := strconv.ParseUint(p.src[start:p.pos], 10, 32)
		for unicode.IsSpace(p.peek()) {
			p.next()
		}
		if err != nil {
			return 0, errors.New(`a "{" repetition needs a number; write \{ for a literal "{"`)
		}
		return n, nil
	}
	low, err := number()
	if err != nil {
		return err
	}
	if p.eat(",") && p.peek() != '}' {
		high, err := number()
		if err != nil {
			return err
		}
		if high < low {
			return errors.New("a repetition range ends below its start")
		}
	}
	if !p.eat("}") {
		return errors.New(`unclosed "{"`)
	}
	return nil
}

// group reads "(...)" or a "(?flags)" setting, and reports whether it left
// something a repetition operator can repeat.
func (p *rustRegex) group() (bool, error) {
	p.next()
	verbose, uni := p.verbose, p.unicode
	p.skipVerbose()
	switch {
	case p.eat("?=") || p.eat("?!") || p.eat("?<=") || p.eat("?<!"):
		return false, errors.New("look-around is not supported")
	case p.eat("?P<") || p.eat("?<"):
		if err := p.groupName(); err != nil {
			return false, err
		}
	case p.eat("?"):
		scoped, err := p.flags()
		if err != nil {
			return false, err
		}
		if !scoped {
			return false, nil // the flags hold for the rest of this group
		}
	}
	if p.depth++; p.depth > rustRegexNestLimit {
		return false, errors.New("nested too deeply")
	}
	if err := p.alternation(); err != nil {
		return false, err
	}
	if !p.eat(")") {
		return false, errors.New(`unclosed "("`)
	}
	p.depth--
	p.verbose, p.unicode = verbose, uni
	return true, nil
}

func (p *rustRegex) groupName() error {
	start := p.pos
	for {
		r := p.next()
		if r == '>' {
			break
		}
		first := p.pos-utf8.RuneLen(r) == start
		ok := r == '_' || unicode.IsLetter(r) ||
			(!first && (r == '.' || r == '[' || r == ']' || unicode.IsNumber(r)))
		if !ok {
			return errors.New("invalid capture group name")
		}
	}
	name := p.src[start : p.pos-1]
	if name == "" || p.names[name] {
		return errors.New("empty or repeated capture group name")
	}
	p.names[name] = true
	return nil
}

// flags reads the flags after "(?" through ":" (scoped to a group, true) or
// ")" (false).
func (p *rustRegex) flags() (bool, error) {
	seen := map[rune]bool{}
	on, dangling := true, false
	for {
		switch r := p.next(); r {
		case ':', ')':
			if dangling || (r == ')' && len(seen) == 0 && on) {
				return false, errors.New("missing flag")
			}
			return r == ':', nil
		case '-':
			if !on {
				return false, errors.New(`repeated "-" in flags`)
			}
			on, dangling = false, true
		case 'i', 'm', 's', 'U', 'u', 'x', 'R':
			if seen[r] {
				return false, errors.New("repeated flag")
			}
			seen[r], dangling = true, false
			switch r {
			case 'x':
				p.verbose = on
			case 'u':
				p.unicode = on
			}
		default:
			return false, errors.New(`unrecognized group: only (?:...), (?<name>...) and the flags i, m, s, U, u, x and R`)
		}
	}
}

// class reads a "[...]" character class, which may nest and hold the set
// operators &&, -- and ~~.
func (p *rustRegex) class() error {
	p.next()
	p.skipVerbose()
	negated := p.eat("^")
	if negated && !p.unicode {
		return errors.New("a negated class can match invalid UTF-8 with the u flag off")
	}
	p.skipVerbose()
	leading := false
	for p.eat("-") {
		leading = true
		p.skipVerbose()
	}
	if !leading {
		p.eat("]") // first in a class, "]" is a literal
	}
	if p.depth++; p.depth > rustRegexNestLimit {
		return errors.New("nested too deeply")
	}
	for {
		p.skipVerbose()
		switch {
		case p.peek() == -1:
			return errors.New(`unclosed "["`)
		case p.eat("]"):
			p.depth--
			return nil
		case p.eat("&&") || p.eat("--") || p.eat("~~"):
		case p.peek() == '[':
			if p.posixClass() {
				continue
			}
			if err := p.class(); err != nil {
				return err
			}
		default:
			if err := p.classRange(); err != nil {
				return err
			}
		}
	}
}

var rustPosixClasses = []string{
	"alnum", "alpha", "ascii", "blank", "cntrl", "digit", "graph", "lower",
	"print", "punct", "space", "upper", "word", "xdigit",
}

// posixClass consumes [:name:] or [:^name:]. Anything else starting "[:" is an
// ordinary nested class.
func (p *rustRegex) posixClass() bool {
	for _, name := range rustPosixClasses {
		if p.eat("[:" + name + ":]") {
			return true
		}
		if p.unicode && p.eat("[:^"+name+":]") {
			return true
		}
	}
	return false
}

// classRange reads one class item, or a range a-z.
func (p *rustRegex) classRange() error {
	low, err := p.classItem()
	if err != nil {
		return err
	}
	p.skipVerbose()
	if p.peek() != '-' {
		return nil
	}
	dash := p.pos
	p.next()
	p.skipVerbose()
	if r := p.peek(); r == ']' || r == '-' {
		p.pos = dash // a literal "-" or the "--" operator
		return nil
	}
	if p.peek() == -1 {
		return errors.New(`unclosed "["`)
	}
	high, err := p.classItem()
	if err != nil {
		return err
	}
	if low < 0 || high < 0 || high < low {
		return errors.New("invalid class range")
	}
	return nil
}

// classItem reads one literal or escape in a class, returning the literal's
// code point, or -1 for a class such as \d.
func (p *rustRegex) classItem() (rune, error) {
	if p.peek() == '\\' {
		return p.escape(true)
	}
	r := p.next()
	if !p.unicode && r >= utf8.RuneSelf {
		return 0, errors.New("a non-ASCII character in a class needs the u flag")
	}
	return r, nil
}

// escape reads a backslash sequence, returning the code point it stands for,
// or -1 for a class or an assertion.
func (p *rustRegex) escape(inClass bool) (rune, error) {
	p.next()
	c := p.next()
	switch {
	case c == -1:
		return 0, errors.New("the pattern ends in a backslash")
	case c >= '0' && c <= '9':
		return 0, errors.New("backreferences are not supported")
	case c == 'x' || c == 'u' || c == 'U':
		return p.hexEscape(map[rune]int{'x': 2, 'u': 4, 'U': 8}[c], inClass)
	case c == 'p' || c == 'P':
		if !p.unicode {
			return 0, errors.New(`\p needs the u flag`)
		}
		return -1, p.property()
	case strings.ContainsRune("dsw", c):
		return -1, nil
	case strings.ContainsRune("DSW", c):
		if !p.unicode {
			return 0, fmt.Errorf(`\%c can match invalid UTF-8 with the u flag off`, c)
		}
		return -1, nil
	case strings.ContainsRune("aftnrv", c):
		return map[rune]rune{'a': '\a', 'f': '\f', 't': '\t', 'n': '\n', 'r': '\r', 'v': '\v'}[c], nil
	case strings.ContainsRune("bBAz<>", c):
		if inClass {
			return 0, fmt.Errorf(`\%c is not allowed in a class`, c)
		}
		if c == 'b' {
			return -1, p.wordBoundary()
		}
		return -1, nil
	case c < utf8.RuneSelf && !unicode.IsLetter(c) && !unicode.IsDigit(c):
		return c, nil // escaped punctuation or space
	}
	return 0, fmt.Errorf(`unrecognized escape \%c`, c)
}

// wordBoundary reads the {start}, {end}, {start-half} or {end-half} that may
// follow \b. A "{" followed by anything else is left as a repetition.
func (p *rustRegex) wordBoundary() error {
	brace := p.pos
	if !p.eat("{") {
		return nil
	}
	name := func() string {
		p.skipVerbose()
		start := p.pos
		for r := p.peek(); r == '-' || (r < utf8.RuneSelf && unicode.IsLetter(r)); r = p.peek() {
			p.next()
			p.skipVerbose()
		}
		return strings.Join(strings.Fields(p.src[start:p.pos]), "")
	}()
	switch {
	case name == "":
		p.pos = brace
		return nil
	case p.eat("}") && (name == "start" || name == "end" || name == "start-half" || name == "end-half"):
		return nil
	}
	return errors.New(`unrecognized \b{...} boundary`)
}

// hexEscape reads the digits of \x, \u or \U: a fixed count, or {...}.
func (p *rustRegex) hexEscape(width int, inClass bool) (rune, error) {
	var digits string
	braced := p.eat("{")
	if braced {
		end := strings.IndexByte(p.src[p.pos:], '}')
		if end < 0 {
			return 0, errors.New("unclosed hex escape")
		}
		digits = p.src[p.pos : p.pos+end]
		p.pos += end + 1
	} else {
		if len(p.src)-p.pos < width {
			return 0, errors.New("short hex escape")
		}
		digits = p.src[p.pos : p.pos+width]
		p.pos += width
	}
	// 31 bits so the rune(n) conversions below cannot wrap to a negative rune.
	n, err := strconv.ParseUint(digits, 16, 31)
	if err != nil || !utf8.ValidRune(rune(n)) {
		return 0, errors.New("invalid hex escape")
	}
	// Without the u flag, \xHH above ASCII is a raw byte.
	if !p.unicode && n >= utf8.RuneSelf && ((width == 2 && !braced) || inClass) {
		return 0, errors.New("a non-ASCII escape needs the u flag")
	}
	return rune(n), nil
}

// property reads the name of \pL or \p{...}. A general category or a script
// is accepted; a name ynh does not know is refused, since Codex drops the hook
// for one it does not know either.
func (p *rustRegex) property() error {
	name := ""
	if p.eat("{") {
		end := strings.IndexByte(p.src[p.pos:], '}')
		if end < 0 {
			return errors.New(`unclosed \p{`)
		}
		name = p.src[p.pos : p.pos+end]
		p.pos += end + 1
	} else if r := p.next(); r != -1 {
		name = string(r)
	}
	key, value, keyed := strings.Cut(name, "!=")
	if !keyed {
		key, value, keyed = strings.Cut(name, "=")
	}
	if !keyed {
		key, value, keyed = strings.Cut(name, ":")
	}
	var ok bool
	switch {
	case !keyed:
		ok = rustCategory(name) || rustScript(name)
	case looseName(key) == "gc" || looseName(key) == "generalcategory":
		ok = rustCategory(value)
	case looseName(key) == "sc" || looseName(key) == "script" ||
		looseName(key) == "scx" || looseName(key) == "scriptextensions":
		ok = rustScript(value)
	}
	if !ok {
		return fmt.Errorf(`unknown Unicode class \p{%s}: use a general category or a script name`, name)
	}
	return nil
}

// looseName folds a Unicode class name the way Rust compares them.
func looseName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '_' || r == '-' {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
	if len(s) > 2 {
		s = strings.TrimPrefix(s, "is")
	}
	return s
}

var rustCategories = strings.Fields(`any assigned ascii
	c other cc control cntrl cf format cn unassigned co privateuse cs surrogate
	l letter lc casedletter ll lowercaseletter lm modifierletter lo otherletter lt titlecaseletter lu uppercaseletter
	m mark combiningmark mc spacingmark me enclosingmark mn nonspacingmark
	n number nd decimalnumber digit nl letternumber no othernumber
	p punctuation punct pc connectorpunctuation pd dashpunctuation pe closepunctuation pf finalpunctuation pi initialpunctuation po otherpunctuation ps openpunctuation
	s symbol sc currencysymbol sk modifiersymbol sm mathsymbol so othersymbol
	z separator zl lineseparator zp paragraphseparator zs spaceseparator`)

func rustCategory(name string) bool {
	return slices.Contains(rustCategories, looseName(name))
}

func rustScript(name string) bool {
	want := looseName(name)
	for script := range unicode.Scripts {
		if looseName(script) == want {
			return true
		}
	}
	return false
}
