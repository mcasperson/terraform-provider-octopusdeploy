package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestVersioningStrategyNonBlankValidator(t *testing.T) {
	for _, valid := range []types.String{types.StringNull(), types.StringUnknown(), types.StringValue("1.2.3"), types.StringValue(" 1.2.3 ")} {
		resp := &validator.StringResponse{}
		versioningStrategyNonBlankValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("template"),
			ConfigValue: valid,
		}, resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", valid)
	}
	for _, invalid := range []string{"", "   ", "\t\n"} {
		resp := &validator.StringResponse{}
		versioningStrategyNonBlankValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("template"),
			ConfigValue: types.StringValue(invalid),
		}, resp)
		require.True(t, resp.Diagnostics.HasError(), "%q", invalid)
	}
}

func TestVersioningStrategyIDValidator(t *testing.T) {
	for _, valid := range []types.String{types.StringNull(), types.StringUnknown(), types.StringValue("Projects-1"), types.StringValue("spaces-1")} {
		resp := &validator.StringResponse{}
		versioningStrategyIDValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("project_id"),
			ConfigValue: valid,
		}, resp)
		require.False(t, resp.Diagnostics.HasError(), "%v", valid)
	}
	for _, invalid := range []string{"", "   ", " Projects-1", "Projects-1 ", "\tProjects-1"} {
		resp := &validator.StringResponse{}
		versioningStrategyIDValidator{}.ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("project_id"),
			ConfigValue: types.StringValue(invalid),
		}, resp)
		require.True(t, resp.Diagnostics.HasError(), "%q", invalid)
	}
}
