package octopusdeploy_framework

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestMergeSortOrderPutsConfiguredFirstAndKeepsTheRestInOrder(t *testing.T) {
	order, unknown := mergeSortOrder(
		[]string{"Environments-3", "Environments-1"},
		[]string{"Environments-1", "Environments-2", "Environments-3", "Environments-4"},
	)

	if want := []string{"Environments-3", "Environments-1", "Environments-2", "Environments-4"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
}

func TestMergeSortOrderReportsUnknownIDs(t *testing.T) {
	order, unknown := mergeSortOrder(
		[]string{"Environments-9", "Environments-2"},
		[]string{"Environments-1", "Environments-2"},
	)

	if want := []string{"Environments-9"}; !slices.Equal(unknown, want) {
		t.Fatalf("unknown = %v, want %v", unknown, want)
	}
	if want := []string{"Environments-2", "Environments-1"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

// Octopus compares IDs without regard to case, and the body must name every
// item exactly once, in the server's spelling.
func TestMergeSortOrderIgnoresCaseAndSendsTheServerSpelling(t *testing.T) {
	order, unknown := mergeSortOrder(
		[]string{"tagsets-2", "TagSets-2"},
		[]string{"TagSets-1", "TagSets-2"},
	)

	if len(unknown) != 0 {
		t.Fatalf("unknown = %v, want none", unknown)
	}
	if want := []string{"TagSets-2", "TagSets-1"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestLeadingSortOrder(t *testing.T) {
	current := []string{"a", "b", "c"}

	cases := map[string]struct {
		n    int
		want []string
	}{
		"import takes everything":        {n: 0, want: []string{"a", "b", "c"}},
		"configured prefix":              {n: 2, want: []string{"a", "b"}},
		"more configured than exist":     {n: 5, want: []string{"a", "b", "c"}},
		"exactly as many as are present": {n: 3, want: []string{"a", "b", "c"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := leadingSortOrder(current, c.n); !slices.Equal(got, c.want) {
				t.Fatalf("leadingSortOrder(%d) = %v, want %v", c.n, got, c.want)
			}
		})
	}
}

func TestWithConfiguredSpellingKeepsTheConfiguredCase(t *testing.T) {
	got := withConfiguredSpelling([]string{"WorkerPools-1", "WorkerPools-2"}, []string{"workerpools-1"})
	if want := []string{"workerpools-1", "WorkerPools-2"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func runSortOrderIDsValidator(t *testing.T, elements []types.String) diag.Diagnostics {
	t.Helper()

	values := make([]attr.Value, 0, len(elements))
	for _, element := range elements {
		values = append(values, element)
	}
	list, diags := types.ListValue(types.StringType, values)
	if diags.HasError() {
		t.Fatalf("unable to build the list: %v", diags)
	}

	resp := &validator.ListResponse{}
	schemas.NewSortOrderIDsValidator(schemas.EnvironmentSortOrderKind).ValidateList(
		context.Background(),
		validator.ListRequest{Path: path.Root("environment_ids"), ConfigValue: list},
		resp)
	return resp.Diagnostics
}

// The list shapes the resource cannot write: a null, a blank, a padded or a
// repeated ID all end in an inconsistent result or a refused write, so the
// plan must refuse them.
func TestSortOrderIDsValidatorRefusesShapesThatCannotBeApplied(t *testing.T) {
	unknown := types.StringUnknown()

	cases := map[string]struct {
		elements []types.String
		wantErr  string
	}{
		"valid IDs pass": {
			elements: []types.String{types.StringValue("Environments-1"), types.StringValue("Environments-2")},
		},
		"null element": {
			elements: []types.String{types.StringValue("Environments-1"), types.StringNull()},
			wantErr:  "Null List Element",
		},
		"blank element": {
			elements: []types.String{types.StringValue("")},
			wantErr:  "Blank ID",
		},
		"padded element": {
			elements: []types.String{types.StringValue(" Environments-1")},
			wantErr:  "Padded ID",
		},
		"ID repeated in another case": {
			elements: []types.String{types.StringValue("Environments-1"), types.StringValue("environments-1")},
			wantErr:  "Repeated ID",
		},
		"ID repeated exactly": {
			elements: []types.String{types.StringValue("Environments-1"), types.StringValue("Environments-1")},
			wantErr:  "Repeated ID",
		},
		"unknown element is left to the apply": {
			elements: []types.String{unknown, types.StringValue("Environments-1")},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			diags := runSortOrderIDsValidator(t, c.elements)
			if c.wantErr == "" {
				if diags.HasError() {
					t.Fatalf("unexpected errors: %v", diags)
				}
				return
			}
			if !diags.HasError() {
				t.Fatalf("want an error containing %q, got none", c.wantErr)
			}
			for _, err := range diags.Errors() {
				if strings.Contains(err.Summary(), c.wantErr) {
					return
				}
			}
			t.Fatalf("want an error containing %q, got %v", c.wantErr, diags)
		})
	}
}

func TestSortOrderSpaceIDProblem(t *testing.T) {
	cases := map[string]struct {
		spaceID string
		wantOK  bool
	}{
		"canonical":        {"Spaces-1", true},
		"lower case":       {"spaces-1", true},
		"empty":            {"", false},
		"path segment":     {"Spaces-1/environments", false},
		"dot segment":      {"Spaces-4506/../Spaces-4506", false},
		"query":            {"Spaces-1?x=1", false},
		"fragment":         {"Spaces-1#f", false},
		"space in value":   {"Spaces-1 ", false},
		"slug":             {"production", false},
		"no number":        {"Spaces-", false},
		"other collection": {"Projects-1", false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			problem := schemas.SortOrderSpaceIDProblem(c.spaceID, schemas.EnvironmentSortOrderKind)
			if c.wantOK && problem != "" {
				t.Fatalf("SortOrderSpaceIDProblem(%q) = %q, want none", c.spaceID, problem)
			}
			if !c.wantOK && problem == "" {
				t.Fatalf("SortOrderSpaceIDProblem(%q) = none, want a problem", c.spaceID)
			}
			if !c.wantOK && schemas.IsSortOrderSpaceID(c.spaceID) {
				t.Fatalf("IsSortOrderSpaceID(%q) = true, want false", c.spaceID)
			}
		})
	}
}

func TestIsSortOrderRace(t *testing.T) {
	race := &core.APIError{
		ErrorMessage: "There was a problem with your request.",
		Errors:       []string{"The sort order for one or more environments was not specified; an item may have been added recently by another user. Please try again."},
	}
	other := &core.APIError{
		ErrorMessage: "There was a problem with your request.",
		Errors:       []string{"Something else went wrong."},
	}

	if !isSortOrderRace(race) {
		t.Fatal("the sort order refusal was not recognised as a race")
	}
	if isSortOrderRace(other) {
		t.Fatal("an unrelated API error was recognised as a race")
	}
	if isSortOrderRace(fmt.Errorf("plain error")) {
		t.Fatal("a non-API error was recognised as a race")
	}
}
