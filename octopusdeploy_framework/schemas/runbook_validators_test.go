package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func runbookValidatorErrors(t *testing.T, v validator.String, value types.String) []string {
	t.Helper()
	resp := &validator.StringResponse{}
	v.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("name"),
		ConfigValue: value,
	}, resp)
	errors := []string{}
	for _, d := range resp.Diagnostics.Errors() {
		errors = append(errors, d.Detail())
	}
	return errors
}

func TestRunbookNameValidator(t *testing.T) {
	v := runbookNameValidator{}
	require.Empty(t, runbookValidatorErrors(t, v, types.StringValue("Maintenance")))
	require.Empty(t, runbookValidatorErrors(t, v, types.StringNull()))
	require.Empty(t, runbookValidatorErrors(t, v, types.StringUnknown()))
	for _, value := range []string{"", "   ", "\t"} {
		require.Len(t, runbookValidatorErrors(t, v, types.StringValue(value)), 1, "blank name %q must be refused", value)
	}
	for _, value := range []string{" Maintenance", "Maintenance ", "  Maintenance  "} {
		require.Len(t, runbookValidatorErrors(t, v, types.StringValue(value)), 1, "padded name %q must be refused", value)
	}
}

func TestRunbookProjectIDValidator(t *testing.T) {
	v := runbookProjectIDValidator{}
	require.Empty(t, runbookValidatorErrors(t, v, types.StringValue("Projects-1")))
	require.Empty(t, runbookValidatorErrors(t, v, types.StringNull()))
	require.Empty(t, runbookValidatorErrors(t, v, types.StringUnknown()))
	for _, value := range []string{"", "   ", " Projects-1", "Projects-1 "} {
		require.Len(t, runbookValidatorErrors(t, v, types.StringValue(value)), 1, "ID %q must be refused", value)
	}
}
