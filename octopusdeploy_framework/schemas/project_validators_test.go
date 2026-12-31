package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// Runs the validators the schema attaches, so a wrong ID prefix in the schema
// itself is caught: octopusdeploy_library_variable_set IDs were once refused.
func TestProjectIncludedLibraryVariableSetsAcceptsLibraryVariableSetIDs(t *testing.T) {
	attribute, ok := ProjectSchema{}.GetResourceSchema().Attributes["included_library_variable_sets"].(schema.SetAttribute)
	require.True(t, ok)

	for name, test := range map[string]struct {
		id      string
		refused bool
	}{
		"library variable set": {id: "LibraryVariableSets-1"},
		"variable set":         {id: "VariableSets-1", refused: true},
		"variables document":   {id: "variableset-LibraryVariableSets-1", refused: true},
		"padded":               {id: " LibraryVariableSets-1", refused: true},
		"blank":                {id: "", refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			req := validator.SetRequest{
				Path:        path.Root("included_library_variable_sets"),
				ConfigValue: types.SetValueMust(types.StringType, []attr.Value{types.StringValue(test.id)}),
			}
			resp := &validator.SetResponse{}
			for _, v := range attribute.Validators {
				v.ValidateSet(context.Background(), req, resp)
			}
			require.Equal(t, test.refused, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		})
	}
}
