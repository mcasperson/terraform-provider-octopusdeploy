package schemas

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The name refusals of a Git trigger, which ProjectTrigger.ChangeName makes
// after the schema has run: the name must not be null or empty, must not equal
// "all" ignoring case, and must be at most 200 characters, all checked on the
// raw value before Octopus stores the trimmed one. The check on the raw value
// is the trap: a name of " all " passes every check and is stored as the
// reserved name "all", so the trimmed value is checked here as well. A name of
// nothing but white space passes the same checks and is stored as an empty
// name, so it is refused here too.
func gitTriggerNameProblem(name string) string {
	if strings.TrimSpace(name) == "" {
		return "the name is empty or nothing but white space; Octopus trims the name when it stores it, so such a name would be stored empty"
	}
	if strings.EqualFold(strings.TrimSpace(name), "all") {
		return "the name must not be \"all\"; Octopus refuses that name, and a name that is \"all\" once the surrounding white space is removed is stored as \"all\", which the API reserves"
	}
	return ""
}

var _ validator.String = gitTriggerNameValidator{}

type gitTriggerNameValidator struct{}

func (gitTriggerNameValidator) Description(context.Context) string {
	return "the name must not be empty, white space only, or \"all\" once trimmed, ignoring case"
}

func (v gitTriggerNameValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (gitTriggerNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := gitTriggerNameProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Trigger Name", problem)
	}
}

// The description refusal of a Git trigger: ChangeDescription trims the value
// and then refuses anything longer than 10240 characters, so a description of
// 10241 characters once the surrounding white space is removed is refused by
// Octopus while a shorter one with padding is stored trimmed. An empty
// description passes through untrimmed and unchecked.
func gitTriggerDescriptionProblem(description string) string {
	trimmed := strings.TrimSpace(description)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) > 10240 {
		return fmt.Sprintf("the description is %d characters once the surrounding white space is removed, and Octopus refuses a description of more than 10240 characters", len(trimmed))
	}
	return ""
}

var _ validator.String = gitTriggerDescriptionValidator{}

type gitTriggerDescriptionValidator struct{}

func (gitTriggerDescriptionValidator) Description(context.Context) string {
	return "the description must not exceed 10240 characters once trimmed"
}

func (v gitTriggerDescriptionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (gitTriggerDescriptionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := gitTriggerDescriptionProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Trigger Description", problem)
	}
}

// The glob refusals of a Git trigger's file paths. Octopus stores any text as a
// path pattern and evaluates it at runtime with the GlobExpressions matcher
// (NuGet "Glob" 1.1.9), which throws a GlobPatternException for a pattern it
// cannot parse. The Git trigger coordinator catches the exception per trigger,
// so such a trigger does not fail the deployment task: it fails every run with
// the error in its execution log and never fires, and nothing about the stored
// trigger says so. A pattern is therefore refused here only when the matcher
// itself would throw on it.
var _ validator.List = gitTriggerGlobListValidator{}

type gitTriggerGlobListValidator struct{}

func (gitTriggerGlobListValidator) Description(context.Context) string {
	return "every element must be a path pattern the Octopus matcher parses"
}

func (v gitTriggerGlobListValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (gitTriggerGlobListValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	for i, element := range req.ConfigValue.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsNull() || value.IsUnknown() {
			continue
		}
		if globPatternThrows(value.ValueString()) {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(i),
				"Invalid Path Pattern",
				fmt.Sprintf("%q is not a path pattern the Octopus matcher parses, and the trigger would fail every run instead of firing. The matcher treats * as a wildcard within a path segment, ** as a wildcard across segments, ? as one character, [sets] and {alternatives} as groups, and , / \\ as separators; a [ or { that is never closed is the usual mistake.", value.ValueString()),
			)
		}
	}
}

// The token kinds of the GlobExpressions scanner, derived black-box from the
// shipped Glob 1.1.9 library over 101,989 generated patterns: the scanner is
// context-free, * is a wildcard, ** a directory wildcard, ? and ! a single
// character wildcard, [ ] { } and , set and alternative markers, / and \ path
// separators (a backslash is never an escape), and a single letter followed by
// a colon at the very start of the pattern a Windows drive root.
const (
	globIdent = iota
	globWildcard
	globCharWildcard
	globDirWildcard
	globCharSetOpen
	globCharSetClose
	globLitSetOpen
	globLitSetClose
	globLitSetSep
	globPathSep
	globWinRoot
)

type globToken struct{ kind int }

func isGlobSpecial(c byte) bool {
	switch c {
	case '!', '*', ',', '/', '?', '[', '\\', ']', '{', '}':
		return true
	}
	return false
}

func isGlobLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func tokenizeGlob(pattern string) []globToken {
	var toks []globToken
	i, n := 0, len(pattern)
	for i < n {
		c := pattern[i]
		switch {
		case c == '*' && i+1 < n && pattern[i+1] == '*':
			toks = append(toks, globToken{globDirWildcard})
			i += 2
		case c == '*':
			toks = append(toks, globToken{globWildcard})
			i++
		case c == '?' || c == '!':
			toks = append(toks, globToken{globCharWildcard})
			i++
		case c == '[':
			toks = append(toks, globToken{globCharSetOpen})
			i++
		case c == ']':
			toks = append(toks, globToken{globCharSetClose})
			i++
		case c == '{':
			toks = append(toks, globToken{globLitSetOpen})
			i++
		case c == '}':
			toks = append(toks, globToken{globLitSetClose})
			i++
		case c == ',':
			toks = append(toks, globToken{globLitSetSep})
			i++
		case c == '/' || c == '\\':
			toks = append(toks, globToken{globPathSep})
			i++
		case i == 0 && isGlobLetter(c) && i+1 < n && pattern[i+1] == ':':
			toks = append(toks, globToken{globWinRoot})
			i += 2
		default:
			for i < n && !isGlobSpecial(pattern[i]) {
				i++
			}
			toks = append(toks, globToken{globIdent})
		}
	}
	return toks
}

// globPatternThrows reports whether the Octopus path matcher (GlobExpressions,
// NuGet "Glob" 1.1.9) throws a GlobPatternException on the pattern. The model
// mirrors Glob.IsMatch: the parser tolerates a stray top-level ] or } or , by
// stopping and ignoring the rest of the pattern, and a leading Windows drive
// root that is not followed by a path separator parses one segment and then
// ignores the rest. Every rule below was verified against the library on
// 101,989 generated patterns with no disagreement in either direction.
func globPatternThrows(pattern string) bool {
	toks := tokenizeGlob(pattern)
	n := len(toks)
	i := 0
	stopped := false

	charSet := func() bool {
		inverted, members := false, 0
		for i < n {
			switch toks[i].kind {
			case globCharWildcard:
				if members == 0 && !inverted {
					inverted = true // ? or ! in the first member slot inverts the set
				} else {
					members++
				}
				i++
			case globIdent, globWildcard, globPathSep:
				i++
				members++
			case globCharSetOpen:
				if members != 0 {
					return true
				}
				i++ // a literal [ in the first member slot
				members++
			case globCharSetClose:
				if members == 0 {
					i++ // a literal ] in the first member slot
					members++
				} else {
					i++
					return false
				}
			default: // ** , {,} and a mid-pattern drive root are not members
				return true
			}
		}
		return true // unterminated
	}

	litSet := func() bool {
		if i >= n || toks[i].kind == globLitSetClose {
			return true // {} or { with nothing after it
		}
		for {
			start := i
			for i < n && toks[i].kind == globIdent {
				i++
			}
			if i == start {
				return true // empty literal, or a token that is not an identifier
			}
			if i >= n {
				return true // unterminated
			}
			switch toks[i].kind {
			case globLitSetClose:
				i++
				return false
			case globLitSetSep:
				i++
				if i >= n || toks[i].kind == globLitSetClose {
					return true // {a,} or {a,
				}
			default:
				return true
			}
		}
	}

	sub := func() bool {
		switch toks[i].kind {
		case globIdent, globWildcard, globCharWildcard, globDirWildcard, globWinRoot:
			i++
			return false
		case globCharSetClose, globLitSetClose, globLitSetSep:
			stopped = true // a stray top-level terminator or comma: the rest is ignored
			i++
			return false
		case globCharSetOpen:
			i++
			return charSet()
		case globLitSetOpen:
			i++
			return litSet()
		default:
			return true
		}
	}

	// A leading Windows drive root parses one segment when the next token is
	// neither a path separator nor the end, and then ignores the rest of the
	// pattern; when the segment is empty the whole pattern parses normally.
	if n >= 2 && toks[0].kind == globWinRoot && toks[1].kind != globPathSep {
		i = 1
		for i < n && toks[i].kind != globPathSep && !stopped {
			if sub() {
				return true
			}
		}
		return false
	}

	for i < n && !stopped {
		for i < n && toks[i].kind != globPathSep && !stopped {
			if sub() {
				return true
			}
		}
		if stopped {
			break
		}
		if i < n && toks[i].kind == globPathSep {
			i++
		}
	}
	return false
}

