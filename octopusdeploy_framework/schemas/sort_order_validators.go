package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ validator.List = sortOrderIDsValidator{}

// sortOrderIDsValidator refuses the list shapes the sort order resources
// cannot write to Octopus. Octopus compares IDs without regard to case, so
// two IDs differing only in case name one item twice and the provider
// collapses them, which would leave the applied value shorter than the
// planned one. A null, blank or padded element is never an ID of the
// collection either.
type sortOrderIDsValidator struct {
	kind SortOrderKind
}

// NewSortOrderIDsValidator builds the validator of one sort order resource's
// ordered ID list.
func NewSortOrderIDsValidator(kind SortOrderKind) validator.List {
	return sortOrderIDsValidator{kind: kind}
}

func (v sortOrderIDsValidator) Description(context.Context) string {
	return "elements must be IDs of the collection, none null, blank or padded, and no two differing only in case"
}

func (v sortOrderIDsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v sortOrderIDsValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	seen := map[string]bool{}
	for i, element := range req.ConfigValue.Elements() {
		if element.IsUnknown() {
			// A value not yet known; the validators run again during the apply.
			continue
		}

		text, ok := element.(types.String)
		if !ok {
			// The schema types the list, so this cannot happen.
			continue
		}

		if text.IsNull() {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(i),
				"Null List Element",
				fmt.Sprintf("Attribute %s must not contain null elements. Every element must be the ID of one of the space's %s.", req.Path, v.kind.Plural),
			)
			continue
		}

		value := text.ValueString()
		switch {
		case value == "":
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(i),
				"Blank ID",
				fmt.Sprintf("Attribute %s must not contain blank elements. Every element must be the ID of one of the space's %s, such as `%s`.", req.Path, v.kind.Plural, v.kind.Example),
			)
		case value != strings.TrimSpace(value):
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(i),
				"Padded ID",
				fmt.Sprintf("Attribute %s element %q has surrounding white space. Octopus stores the IDs of %s without it, so the element would never match one. Use trimspace() to remove it.", req.Path, value, v.kind.Plural),
			)
		}

		key := strings.ToLower(value)
		if seen[key] {
			resp.Diagnostics.AddAttributeError(
				req.Path.AtListIndex(i),
				"Repeated ID",
				fmt.Sprintf("Attribute %s lists %q twice. Octopus compares IDs without regard to case, so both elements name the same %s; list it once.", req.Path, value, v.kind.Singular),
			)
			continue
		}
		seen[key] = true
	}
}

// sortOrderSpaceID matches the ID Octopus allocates to a space. The provider
// writes a space ID into request paths, so anything else could address another
// endpoint or leave a value in the state that no later request agrees with.
var sortOrderSpaceID = regexp.MustCompile(`^(?i:spaces)-\d+$`)

// IsSortOrderSpaceID reports whether spaceID has the shape Octopus gives to a
// space, and is therefore safe to write into a request path.
func IsSortOrderSpaceID(spaceID string) bool {
	return sortOrderSpaceID.MatchString(spaceID)
}

// SortOrderSpaceIDProblem answers why spaceID cannot be the space of the sort
// order resources, or "" when it can. An empty value is refused rather than
// falling back to the provider's space: Octopus answers the space's real ID,
// which the configuration would never match.
func SortOrderSpaceIDProblem(spaceID string, kind SortOrderKind) string {
	if spaceID == "" {
		return fmt.Sprintf("Attribute space_id is empty. Octopus orders the %s of the provider's space and answers the space's real ID, so the configuration would never match. Leave space_id out to use the provider's space.", kind.Plural)
	}
	if !sortOrderSpaceID.MatchString(spaceID) {
		return fmt.Sprintf("Attribute space_id %q is not the ID of a space. A space ID looks like Spaces-1 and holds nothing else: a path, a query, a fragment or a name does not address a space.", spaceID)
	}
	return ""
}