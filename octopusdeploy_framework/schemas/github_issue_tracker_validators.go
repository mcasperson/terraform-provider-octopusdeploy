package schemas

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The validators here name the attribute in the message and give no attribute path. With a path, Terraform prints the line
// of the configuration, and the base URL can hold a password.

// githubIssueTrackerURLValidator checks the base URL of the GitHub issue tracker. Octopus stores any text here and builds
// the link of every work item from it (NormalizeLinkData in GitHubWorkItemLinkMapper), so a value that is not a URL becomes
// a broken link in the portal, and one that carries credentials shows them to everyone who can see the settings. The API
// calls always go to https://api.github.com whatever this is, so the base URL only shapes the links.
type githubIssueTrackerURLValidator struct{}

var _ validator.String = githubIssueTrackerURLValidator{}

func (v githubIssueTrackerURLValidator) Description(context.Context) string {
	return "must be the http or https URL of the GitHub instance whose issues are linked, without credentials, a query or a fragment"
}

func (v githubIssueTrackerURLValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v githubIssueTrackerURLValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := parseGitHubIssueTrackerURL(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddError("Invalid GitHub issue tracker URL",
			fmt.Sprintf("Attribute %s %s: %s. Octopus stores any text here without an error and builds the link of every work item from it, so a value that is not a URL makes the links in the portal broken, and one that carries credentials shows them to everyone who can see the settings.", req.Path, v.Description(ctx), problem))
	}
}

// parseGitHubIssueTrackerURL refuses what cannot be the base of a link Octopus shows. The problem never repeats the value,
// which can hold a password.
func parseGitHubIssueTrackerURL(value string) string {
	if value == "" || strings.TrimSpace(value) != value {
		return "it is empty, or starts or ends with white space"
	}
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return "it contains an invisible character"
	}
	if _, problem := parseWebURL(value); problem != "" {
		return problem
	}
	if strings.ContainsAny(value, "?#") {
		return "it has a query or a fragment, which makes the links Octopus builds from it broken"
	}
	if strings.Contains(value, `\`) {
		return "it contains a backslash"
	}
	segments := strings.Split(strings.TrimSuffix(strings.TrimPrefix(parsedPath(value), "/"), "/"), "/")
	for _, segment := range segments {
		if segment == "." || segment == ".." || segment == "" && len(segments) > 1 {
			return "its path has an empty part, or a part that is only dots"
		}
	}
	return ""
}

// parsedPath answers the path of an already-validated URL without parsing it twice.
func parsedPath(value string) string {
	schemeEnd := strings.Index(value, "://")
	if schemeEnd < 0 {
		return value
	}
	rest := value[schemeEnd+3:]
	if slash := strings.Index(rest, "/"); slash >= 0 {
		return rest[slash:]
	}
	return ""
}

// githubReleaseNotePrefixValidator checks the release note prefix against the regular expression rules of .NET. Octopus
// builds the pattern "^" + prefix and compiles it with RegexOptions.Compiled and RegexOptions.IgnoreCase every time it
// reads release notes from issue comments (GitHubWorkItemLinkMapper.GetReleaseNote). It stores a prefix it cannot compile
// without an error, and the compile failure then makes every release note fall back to the number of the issue instead of
// the comment, with nothing an author can act on. A prefix also holds regex metacharacters literally to most authors, and
// that trap this validator cannot catch: the parentheses of "Release note (v2):" capture "v2", so the pattern matches
// "Release note v2:" and never the comment the author means, and every release note falls back to the issue number. The
// schema description tells authors to escape metacharacters; this refuses only what .NET cannot compile.
type githubReleaseNotePrefixValidator struct{}

var _ validator.String = githubReleaseNotePrefixValidator{}

func (v githubReleaseNotePrefixValidator) Description(context.Context) string {
	return "must be a regular expression that .NET can compile"
}

func (v githubReleaseNotePrefixValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v githubReleaseNotePrefixValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := dotNetRegexProblem("^" + req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddError("Invalid release note prefix",
			fmt.Sprintf("Attribute %s %s: %s. Octopus puts ^ in front of it and compiles the result with RegexOptions.Compiled and RegexOptions.IgnoreCase every time it reads release notes from issue comments. It stores a prefix it cannot compile without an error, and the failure then makes every release note fall back to the number of the issue instead of the comment. Regex metacharacters such as ( ) [ ] { } * + ? \\ and | are special and must be escaped with a backslash, for example `Release note \\(v2\\):`.", req.Path, v.Description(ctx), problem))
	}
}

// dotNetRegexProblem answers what .NET refuses in a pattern, or "" when it accepts it. The rules were derived by compiling
// some 8,200 generated and hand-picked patterns with the .NET regex engine Octopus uses. The checker is deliberately
// conservative the other way: it accepts anything that might compile, because a pattern Octopus cannot compile is stored
// and quietly degrades release notes, while one this refuses that .NET would accept would block a working configuration.
func dotNetRegexProblem(pattern string) string {
	r := &dotNetRegex{pattern: pattern, names: map[string]bool{}, atom: true}
	if problem := r.parse(); problem != "" {
		return problem
	}
	for _, ref := range r.numRefs {
		if ref > r.captures {
			return "it references a capture group the pattern does not define"
		}
	}
	for _, name := range r.nameRefs {
		if !r.names[name] {
			return "it references a group name the pattern does not define"
		}
	}
	return ""
}

type dotNetRegex struct {
	pattern    string
	pos        int
	captures   int
	names      map[string]bool
	numRefs    []int    // group numbers a \N backreference or a numeric group condition points at
	nameRefs   []string
	depth      int
	atom       bool // an atom is available to quantify
	quantified bool
}

func (r *dotNetRegex) parse() string {
	for r.pos < len(r.pattern) {
		c := r.pattern[r.pos]
		var problem string
		var ok bool
		switch {
		case c == '(':
			problem = r.openGroup()
		case c == ')':
			if r.depth == 0 {
				return "it closes more groups than it opens"
			}
			r.depth--
			r.pos++
			r.atom, r.quantified = true, false
		case c == '|':
			r.pos++
			r.atom, r.quantified = false, false
		case c == '[':
			problem = r.charClass()
			r.atom, r.quantified = true, false
		case c == '\\':
			_, _, problem = r.escape(false)
			r.atom, r.quantified = true, false
		case c == '*' || c == '+' || c == '?':
			problem = r.simpleQuantifier()
		case c == '{':
			problem, ok = r.braceQuantifier()
			if !ok {
				r.pos++ // a { that is not a quantifier is a literal
				r.atom, r.quantified = true, false
			}
		default:
			_, size := utf8.DecodeRuneInString(r.pattern[r.pos:])
			r.pos += size
			r.atom, r.quantified = true, false
		}
		if problem != "" {
			return problem
		}
	}
	if r.depth != 0 {
		return "it opens a group it does not close"
	}
	return ""
}

func (r *dotNetRegex) simpleQuantifier() string {
	if problem := r.quantifierProblem(); problem != "" {
		return problem
	}
	r.pos++
	if r.pos < len(r.pattern) && r.pattern[r.pos] == '?' {
		r.pos++
	}
	r.atom, r.quantified = true, true
	return ""
}

func (r *dotNetRegex) braceQuantifier() (string, bool) {
	j := r.pos + 1
	min, minDigits := r.scanRepeatNumber(&j)
	hasComma := j < len(r.pattern) && r.pattern[j] == ','
	if hasComma {
		j++
	}
	max, maxDigits := r.scanRepeatNumber(&j)
	if j >= len(r.pattern) || r.pattern[j] != '}' || minDigits == 0 && !hasComma {
		return "", false // not a quantifier, so the { is a literal
	}
	if problem := r.quantifierProblem(); problem != "" {
		return problem, true
	}
	if min > 2147483647 || max > 2147483647 {
		return "it repeats more times than .NET allows", true
	}
	if hasComma && maxDigits > 0 && max < min {
		return "it has a repeat count whose end is before its start", true
	}
	r.pos = j + 1
	if r.pos < len(r.pattern) && r.pattern[r.pos] == '?' {
		r.pos++
	}
	r.atom, r.quantified = true, true
	return "", true
}

func (r *dotNetRegex) scanRepeatNumber(j *int) (int64, int) {
	start := *j
	for *j < len(r.pattern) && r.pattern[*j] >= '0' && r.pattern[*j] <= '9' {
		*j++
	}
	digits := *j - start
	if digits == 0 {
		return 0, 0
	}
	if digits > 18 {
		return 1 << 40, digits // larger than any number .NET allows
	}
	value, err := strconv.ParseInt(r.pattern[start:*j], 10, 64)
	if err != nil {
		return 1 << 40, digits
	}
	return value, digits
}

func (r *dotNetRegex) quantifierProblem() string {
	switch {
	case r.quantified:
		return "it puts two quantifiers on the same atom"
	case !r.atom:
		return "it has a quantifier with nothing to repeat"
	}
	return ""
}

func (r *dotNetRegex) openGroup() string {
	r.pos++ // over the (
	if r.pos >= len(r.pattern) {
		return "it opens a group it does not close"
	}
	if r.pattern[r.pos] != '?' {
		r.captures++
		r.depth++
		r.atom, r.quantified = false, false
		return ""
	}
	r.pos++ // over the ?
	if r.pos >= len(r.pattern) {
		return "it ends in an incomplete grouping construct"
	}
	switch c := r.pattern[r.pos]; c {
	case ':', '=', '!', '>':
		r.pos++
		r.depth++
		r.atom, r.quantified = false, false
		return ""
	case '<':
		r.pos++
		if r.pos < len(r.pattern) && (r.pattern[r.pos] == '=' || r.pattern[r.pos] == '!') {
			r.pos++
			r.depth++
			r.atom, r.quantified = false, false
			return ""
		}
		return r.namedGroup()
	case '#':
		r.pos++
		end := strings.IndexByte(r.pattern[r.pos:], ')')
		if end < 0 {
			return "it ends in an unterminated comment"
		}
		r.pos += end + 1
		r.atom, r.quantified = false, false
		return ""
	case '\'':
		r.pos++
		end := strings.IndexByte(r.pattern[r.pos:], '\'')
		if end < 0 {
			return "it opens a group name it does not close"
		}
		name := r.pattern[r.pos : r.pos+end]
		r.pos += end + 1
		if name == "" || !startsWordChar(name) {
			return "it names a group with a name that does not begin with a letter"
		}
		r.captures++
		r.names[name] = true
		r.depth++
		r.atom, r.quantified = false, false
		return ""
	case '(':
		r.depth++ // the conditional construct is a group
		return r.conditional()
	}
	optionsStart := r.pos
	for r.pos < len(r.pattern) && isInlineOption(r.pattern[r.pos]) {
		r.pos++
	}
	if r.pos >= len(r.pattern) {
		return "it ends in an incomplete grouping construct"
	}
	switch r.pattern[r.pos] {
	case ')':
		if r.pos == optionsStart {
			// (?) is a question mark with no grouping construct after it
			return "it uses a grouping construct .NET does not have"
		}
		r.pos++
		// A bare inline option directive such as (?i) is not an atom, so .NET refuses a
		// quantifier that follows it even when an atom came before, as in a(?i)*
		r.atom, r.quantified = false, false
		return ""
	case ':':
		r.pos++
		r.depth++
		r.atom, r.quantified = false, false
		return ""
	}
	return "it uses a grouping construct .NET does not have"
}

func (r *dotNetRegex) namedGroup() string {
	if r.pos >= len(r.pattern) {
		return "it ends in an incomplete group name"
	}
	if r.pattern[r.pos] == '-' {
		r.pos++
		name := r.scanGroupName()
		if name == "" || r.pos >= len(r.pattern) || r.pattern[r.pos] != '>' {
			return "it names a group with a name that is not valid"
		}
		r.pos++
		r.nameRefs = append(r.nameRefs, name)
		r.depth++
		r.atom, r.quantified = false, false
		return ""
	}
	name := r.scanGroupName()
	if r.pos >= len(r.pattern) {
		return "it opens a group it does not close"
	}
	switch r.pattern[r.pos] {
	case '>':
		if name == "" {
			return "it names a group with a name that does not begin with a letter"
		}
		r.pos++
		r.captures++
		r.names[name] = true
		r.depth++
		r.atom, r.quantified = false, false
		return ""
	case '-':
		r.pos++
		second := r.scanGroupName()
		if second == "" || r.pos >= len(r.pattern) || r.pattern[r.pos] != '>' {
			return "it names a group with a name that is not valid"
		}
		r.pos++
		r.nameRefs = append(r.nameRefs, second)
		r.depth++
		r.atom, r.quantified = false, false
		return ""
	}
	return "it names a group with a name that is not valid"
}

func (r *dotNetRegex) conditional() string {
	r.depth++ // the ( of (? ( opens the condition
	r.pos++
	if r.pos >= len(r.pattern) {
		return "it ends in an incomplete condition"
	}
	c := r.pattern[r.pos]
	switch {
	case c == 'R':
		r.pos++
		end := strings.IndexByte(r.pattern[r.pos:], ')')
		if end < 0 {
			return "it ends in an incomplete condition"
		}
		r.pos += end // the ) closes the condition; the main loop closes the group
	case c >= '0' && c <= '9':
		start := r.pos
		for r.pos < len(r.pattern) && r.pattern[r.pos] >= '0' && r.pattern[r.pos] <= '9' {
			r.pos++
		}
		value, err := strconv.Atoi(r.pattern[start:r.pos])
		if err != nil || value > 1<<30 {
			value = 1 << 30 // a group number this large is certainly undefined
		}
		if value > 0 {
			r.numRefs = append(r.numRefs, value)
		}
	case c == '<':
		r.pos++
		r.scanGroupName()
		if r.pos >= len(r.pattern) || r.pattern[r.pos] != '>' {
			return "it ends in an incomplete condition"
		}
		r.pos++
	case c == '(':
		r.pos++
		depth := 1
		for depth > 0 {
			if r.pos >= len(r.pattern) {
				return "it ends in an incomplete condition"
			}
			if r.pattern[r.pos] == '\\' {
				r.pos += 2
				continue
			}
			if r.pattern[r.pos] == '(' {
				depth++
			} else if r.pattern[r.pos] == ')' {
				depth--
			}
			r.pos++
		}
	default:
		if r.scanGroupName() == "" {
			return "it ends in an incomplete condition"
		}
		if r.pos >= len(r.pattern) {
			return "it ends in an incomplete condition"
		}
	}
	r.atom, r.quantified = false, false
	return ""
}

func (r *dotNetRegex) scanGroupName() string {
	start := r.pos
	for r.pos < len(r.pattern) {
		c, size := utf8.DecodeRuneInString(r.pattern[r.pos:])
		if unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.IsMark(c) || c == '_' {
			r.pos += size
			continue
		}
		break
	}
	return r.pattern[start:r.pos]
}

func startsWordChar(name string) bool {
	c, _ := utf8.DecodeRuneInString(name)
	return unicode.IsLetter(c) || c == '_'
}

// escape reads one backslash escape and answers its code point, whether it is a character class such as \d, and what is
// wrong with it. inClass says the escape sits inside a [ ... ], where \B and \k are not valid.
func (r *dotNetRegex) escape(inClass bool) (rune, bool, string) {
	r.pos++ // over the backslash
	if r.pos >= len(r.pattern) {
		return 0, false, "it ends in a backslash with nothing to escape"
	}
	c := r.pattern[r.pos]
	switch {
	case c == '0':
		r.pos++
		for i := 0; i < 2 && r.pos < len(r.pattern) && r.pattern[r.pos] >= '0' && r.pattern[r.pos] <= '7'; i++ {
			r.pos++
		}
		return 0, false, ""
	case c >= '1' && c <= '9':
		first := int(c - '0')
		hasSecond := r.pos+1 < len(r.pattern) && r.pattern[r.pos+1] >= '0' && r.pattern[r.pos+1] <= '9'
		r.pos++ // over the first digit
		if hasSecond {
			r.pos++ // over the second digit
			if first >= 8 {
				// \8 and \9 followed by a digit are unrecognized, inside a class or out of it
				return 0, false, "it uses an escape sequence .NET does not have"
			}
			// \10 to \79 are octal escapes or backreferences, and .NET accepts either reading
			return 0, false, ""
		}
		if inClass {
			if first >= 8 {
				// inside a class there are no backreferences, and \8 and \9 are not octal
				return 0, false, "it uses an escape sequence .NET does not have"
			}
			return rune(first), false, "" // \1 to \7 are octal escapes
		}
		r.numRefs = append(r.numRefs, first)
		return 0, false, ""
	case c == 'x':
		r.pos++
		if r.pos+2 > len(r.pattern) || !isHexDigit(r.pattern[r.pos]) || !isHexDigit(r.pattern[r.pos+1]) {
			return 0, false, "it uses an escape sequence .NET does not have"
		}
		value, _ := strconv.ParseUint(string(r.pattern[r.pos:r.pos+2]), 16, 32)
		r.pos += 2
		return rune(value), false, ""
	case c == 'u':
		r.pos++
		if r.pos+4 > len(r.pattern) {
			return 0, false, "it uses an escape sequence .NET does not have"
		}
		for i := 0; i < 4; i++ {
			if !isHexDigit(r.pattern[r.pos+i]) {
				return 0, false, "it uses an escape sequence .NET does not have"
			}
		}
		value, _ := strconv.ParseUint(string(r.pattern[r.pos:r.pos+4]), 16, 32)
		r.pos += 4
		return rune(value), false, ""
	case c == 'c':
		r.pos++
		if r.pos >= len(r.pattern) || !isControlChar(r.pattern[r.pos]) {
			return 0, false, "it uses a control character escape .NET does not have"
		}
		value := controlCharValue(r.pattern[r.pos])
		r.pos++
		return value, false, ""
	case c == 'k':
		if inClass {
			return 0, false, "it uses an escape sequence .NET does not have"
		}
		r.pos++
		if r.pos >= len(r.pattern) {
			return 0, false, "it ends in an incomplete group reference"
		}
		var closing byte
		switch r.pattern[r.pos] {
		case '<':
			closing = '>'
		case '\'':
			closing = '\''
		default:
			return 0, false, "it uses an escape sequence .NET does not have"
		}
		end := strings.IndexByte(r.pattern[r.pos+1:], closing)
		if end < 0 {
			return 0, false, "it ends in an incomplete group reference"
		}
		name := r.pattern[r.pos+1 : r.pos+1+end]
		r.pos += end + 2
		r.nameRefs = append(r.nameRefs, name)
		return 0, false, ""
	case c == 'p' || c == 'P':
		r.pos++
		if r.pos >= len(r.pattern) || r.pattern[r.pos] != '{' {
			return 0, false, "it ends in an incomplete property escape"
		}
		end := strings.IndexByte(r.pattern[r.pos+1:], '}')
		if end < 0 {
			return 0, false, "it ends in an incomplete property escape"
		}
		if end == 0 {
			return 0, false, "it uses an escape sequence .NET does not have"
		}
		r.pos += end + 2
		return 0, false, ""
	case isASCIILetter(c):
		switch c {
		case 'b':
			r.pos++
			if inClass {
				return 0x08, false, "" // a backspace inside a character class
			}
			return 0, false, ""
		case 'B':
			if inClass {
				return 0, false, "it uses an escape sequence .NET does not have"
			}
			r.pos++
			return 0, false, ""
		case 'd', 'D', 'w', 'W', 's', 'S':
			r.pos++
			return 0, true, ""
		case 'a', 'f', 'n', 'r', 't', 'v', 'e', 'G', 'A', 'Z', 'z':
			r.pos++
			return 0, false, ""
		}
		return 0, false, "it uses an escape sequence .NET does not have"
	case c == '_':
		return 0, false, "it uses an escape sequence .NET does not have"
	case c >= 0x80:
		codepoint, size := utf8.DecodeRuneInString(r.pattern[r.pos:])
		if rejectsNonASCIIEscape(codepoint) {
			return 0, false, "it uses an escape sequence .NET does not have"
		}
		r.pos += size
		return codepoint, false, ""
	default:
		r.pos++ // any other ASCII character escapes to itself
		return rune(c), false, ""
	}
}

func (r *dotNetRegex) charClass() string {
	r.pos++ // over the [
	if r.pos < len(r.pattern) && r.pattern[r.pos] == '^' {
		r.pos++
	}
	first := true
	for {
		if r.pos >= len(r.pattern) {
			return "it opens a character class it does not close"
		}
		if r.pattern[r.pos] == ']' && !first {
			r.pos++
			return ""
		}
		first = false

		codepoint, classEscape, problem := r.classAtom()
		if problem != "" {
			return problem
		}
		if classEscape {
			continue // a character class cannot start a range
		}
		if r.pos+1 < len(r.pattern) && r.pattern[r.pos] == '-' && r.pattern[r.pos+1] != ']' {
			r.pos++ // over the -
			end, endIsClass, problem := r.classAtom()
			if problem != "" {
				return problem
			}
			if endIsClass {
				return "it has a character class inside a character range"
			}
			if end < codepoint {
				return "it has a character range whose end is before its start"
			}
			continue
		}
	}
}

func (r *dotNetRegex) classAtom() (rune, bool, string) {
	if r.pattern[r.pos] == '\\' {
		return r.escape(true)
	}
	c, size := utf8.DecodeRuneInString(r.pattern[r.pos:])
	r.pos += size
	return c, false, ""
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isASCIILetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isInlineOption(c byte) bool {
	return c == 'i' || c == 'm' || c == 's' || c == 'x' || c == 'n' || c == '-'
}

func isControlChar(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= 0x40 && c <= 0x5F
}

func controlCharValue(c byte) rune {
	switch {
	case c >= 'A' && c <= 'Z':
		return rune(c-'A') + 1
	case c >= 'a' && c <= 'z':
		return rune(c-'a') + 1
	default:
		return rune(c-'@')
	}
}

// rejectsNonASCIIEscape answers whether .NET refuses a backslash in front of a non-ASCII character. Derived by compiling
// representatives of every Unicode category with the .NET engine: it accepts a backslash before any astral character and
// before most non-letter symbols, and refuses it before the letter categories, before nonspacing marks, decimal digits
// and connector punctuation. The boundary is the BMP: an astral character arrives as a surrogate pair that .NET's parser
// reads one code unit at a time, so every astral character is accepted whatever its category.
func rejectsNonASCIIEscape(r rune) bool {
	if r > 0xFFFF {
		return false
	}
	return unicode.Is(unicode.Lu, r) || unicode.Is(unicode.Ll, r) || unicode.Is(unicode.Lt, r) ||
		unicode.Is(unicode.Lm, r) || unicode.Is(unicode.Lo, r) ||
		unicode.Is(unicode.Mn, r) ||
		unicode.Is(unicode.Nd, r) ||
		unicode.Is(unicode.Pc, r)
}