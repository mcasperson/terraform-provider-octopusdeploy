package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func testInsightsReportText(t *testing.T, validate func(string) bool, valid, invalid []string) {
	t.Helper()
	for _, value := range valid {
		require.False(t, validate(value), "%q", value)
	}
	for _, value := range invalid {
		require.True(t, validate(value), "%q", value)
	}
}

func TestInsightsReportNameValidator(t *testing.T) {
	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		insightsReportNameValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		return resp.Diagnostics.HasError()
	}

	// The length is counted the way .NET counts it, in UTF-16 code units: '🀄' is a surrogate pair, so 100 of them
	// reach the 200-character limit and 101 pass it.
	testInsightsReportText(t, validate,
		[]string{"Release cadence", strings.Repeat("a", 200), strings.Repeat("☃", 200), strings.Repeat("🀄", 100)},
		[]string{"", "   ", "  padded  ", "all", "ALL", "All", strings.Repeat("a", 201), strings.Repeat("☃", 201), strings.Repeat("🀄", 101)},
	)
}

func TestInsightsReportDescriptionValidator(t *testing.T) {
	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		insightsReportDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		return resp.Diagnostics.HasError()
	}

	testInsightsReportText(t, validate,
		[]string{"", "How often we ship", strings.Repeat("d", 1000)},
		[]string{" padded ", "   ", strings.Repeat("d", 1001)},
	)
}

func TestInsightsReportEnvironmentGroupNameValidator(t *testing.T) {
	validate := func(value string) bool {
		resp := &validator.StringResponse{}
		insightsReportEnvironmentGroupNameValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, resp)
		return resp.Diagnostics.HasError()
	}

	// Unlike the report name, Octopus keeps the white space of a group name as written, so padding is allowed.
	testInsightsReportText(t, validate,
		[]string{"Production", " padded ", strings.Repeat("g", 200)},
		[]string{"", "   ", "all", "ALL", strings.Repeat("g", 201)},
	)
}