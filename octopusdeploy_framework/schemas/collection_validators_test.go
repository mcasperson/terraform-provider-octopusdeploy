package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// A single day was never checked, and a day that is not known yet has to be left alone.
func TestDaysOfWeekValidator(t *testing.T) {
	day, unknown := types.StringValue, types.StringUnknown()
	for name, test := range map[string]struct {
		days  []attr.Value
		error string
	}{
		"empty":                       {nil, ""},
		"one day":                     {[]attr.Value{day("Monday")}, ""},
		"in order":                    {[]attr.Value{day("Sunday"), day("Monday"), day("Saturday")}, ""},
		"one misspelled day":          {[]attr.Value{day("Funday")}, "Invalid day of week"},
		"lower case":                  {[]attr.Value{day("monday")}, "Invalid day of week"},
		"first day misspelled":        {[]attr.Value{day("Funday"), day("Monday")}, "Invalid day of week"},
		"last day misspelled":         {[]attr.Value{day("Monday"), day("Funday")}, "Invalid day of week"},
		"null":                        {[]attr.Value{day("Monday"), types.StringNull()}, "Invalid day of week"},
		"wrong order":                 {[]attr.Value{day("Friday"), day("Monday")}, "Invalid day order"},
		"repeated":                    {[]attr.Value{day("Monday"), day("Monday")}, "Invalid day order"},
		"unknown":                     {[]attr.Value{unknown}, ""},
		"unknown between":             {[]attr.Value{day("Monday"), unknown, day("Friday")}, ""},
		"wrong order around unknown":  {[]attr.Value{day("Friday"), unknown, day("Monday")}, "Invalid day order"},
		"misspelled day with unknown": {[]attr.Value{unknown, day("Funday")}, "Invalid day of week"},
	} {
		t.Run(name, func(t *testing.T) {
			req := validator.ListRequest{Path: path.Root("days_of_week"), ConfigValue: types.ListValueMust(types.StringType, test.days)}
			var resp validator.ListResponse
			NewDaysOfWeekValidator().ValidateList(context.Background(), req, &resp)
			if test.error == "" {
				require.Empty(t, resp.Diagnostics)
				return
			}
			require.Len(t, resp.Diagnostics, 1)
			require.Equal(t, test.error, resp.Diagnostics[0].Summary())
		})
	}
}

func TestStrategyAttributeValidator(t *testing.T) {
	unknown, null := any(tftypes.UnknownValue), any(nil)
	const required, forbidden = "Missing Required Field", "Invalid Field"
	for name, test := range map[string]struct {
		strategy, quantity, unit any
		quantityError, unitError string
	}{
		"count":                 {"Count", 3, "Items", "", ""},
		"count without values":  {"Count", null, null, required, required},
		"count unknown values":  {"Count", unknown, unknown, "", ""},
		"default":               {"Default", null, null, "", ""},
		"default with values":   {"Default", 3, "Items", forbidden, forbidden},
		"forever with unit":     {"Forever", null, "Items", "", forbidden},
		"default unknown value": {"Default", unknown, unknown, "", ""},
		"unknown strategy":      {unknown, 3, null, "", ""},
		"null strategy":         {null, 3, null, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"strategy": tftypes.String, "quantity_to_keep": tftypes.Number, "unit": tftypes.String}}
			config := tfsdk.Config{
				Schema: resourceSchema.Schema{Attributes: map[string]resourceSchema.Attribute{
					"strategy":         resourceSchema.StringAttribute{Required: true},
					"quantity_to_keep": resourceSchema.Int64Attribute{Optional: true},
					"unit":             resourceSchema.StringAttribute{Optional: true},
				}},
				Raw: tftypes.NewValue(objectType, map[string]tftypes.Value{
					"strategy":         tftypes.NewValue(tftypes.String, test.strategy),
					"quantity_to_keep": tftypes.NewValue(tftypes.Number, test.quantity),
					"unit":             tftypes.NewValue(tftypes.String, test.unit),
				}),
			}
			check := func(expected string, summaries []string) {
				if expected == "" {
					require.Empty(t, summaries)
				} else {
					require.Equal(t, []string{expected}, summaries)
				}
			}

			quantityReq := validator.Int64Request{Config: config, Path: path.Root("quantity_to_keep"), PathExpression: path.MatchRoot("quantity_to_keep")}
			require.Empty(t, config.GetAttribute(context.Background(), quantityReq.Path, &quantityReq.ConfigValue))
			var quantityResp validator.Int64Response
			NewStrategyAttributeValidator("Count").ValidateInt64(context.Background(), quantityReq, &quantityResp)
			var summaries []string
			for _, d := range quantityResp.Diagnostics {
				summaries = append(summaries, d.Summary())
			}
			check(test.quantityError, summaries)

			unitReq := validator.StringRequest{Config: config, Path: path.Root("unit"), PathExpression: path.MatchRoot("unit")}
			require.Empty(t, config.GetAttribute(context.Background(), unitReq.Path, &unitReq.ConfigValue))
			var unitResp validator.StringResponse
			NewStrategyAttributeValidator("Count").ValidateString(context.Background(), unitReq, &unitResp)
			summaries = nil
			for _, d := range unitResp.Diagnostics {
				summaries = append(summaries, d.Summary())
			}
			check(test.unitError, summaries)
		})
	}
}
