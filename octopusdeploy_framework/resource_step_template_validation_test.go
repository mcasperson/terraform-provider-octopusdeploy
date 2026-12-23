package octopusdeploy_framework

import (
	"context"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestValidateStepTemplateParameters_UnknownList(t *testing.T) {
	data := &schemas.StepTemplateTypeResourceModel{
		Parameters: types.ListUnknown(types.ObjectType{
			AttrTypes: schemas.GetStepTemplateParameterTypeAttributes(),
		}),
	}

	diags := validateStepTemplateParameters(context.Background(), data)

	if diags.HasError() {
		t.Errorf("expected no errors for unknown parameters list, got: %v", diags)
	}
}

func TestValidateStepTemplateParameters_NullList(t *testing.T) {
	data := &schemas.StepTemplateTypeResourceModel{
		Parameters: types.ListNull(types.ObjectType{
			AttrTypes: schemas.GetStepTemplateParameterTypeAttributes(),
		}),
	}

	diags := validateStepTemplateParameters(context.Background(), data)

	if diags.HasError() {
		t.Errorf("expected no errors for null parameters list, got: %v", diags)
	}
}

func TestValidateStepTemplateParameters_Valid(t *testing.T) {
	displaySettings, _ := types.MapValue(types.StringType, map[string]attr.Value{
		"Octopus.ControlType": types.StringValue("SingleLineText"),
	})

	paramObj, _ := types.ObjectValue(
		schemas.GetStepTemplateParameterTypeAttributes(),
		map[string]attr.Value{
			"id":                      types.StringValue("test-id"),
			"name":                    types.StringValue("TestParam"),
			"label":                   types.StringValue("Test Parameter"),
			"help_text":               types.StringValue("Help text"),
			"default_value":           types.StringValue("default_value"),
			"default_sensitive_value": types.StringNull(),
			"display_settings":        displaySettings,
		},
	)

	paramList, _ := types.ListValue(
		types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()},
		[]attr.Value{paramObj},
	)

	data := &schemas.StepTemplateTypeResourceModel{
		Parameters: paramList,
	}

	diags := validateStepTemplateParameters(context.Background(), data)

	if diags.HasError() {
		t.Errorf("expected no errors for valid parameters, got: %v", diags)
	}
}

func TestValidateStepTemplateParameters_SensitiveWithDefaultValue(t *testing.T) {
	displaySettings, _ := types.MapValue(types.StringType, map[string]attr.Value{
		"Octopus.ControlType": types.StringValue("Sensitive"),
	})

	paramObj, _ := types.ObjectValue(
		schemas.GetStepTemplateParameterTypeAttributes(),
		map[string]attr.Value{
			"id":                      types.StringValue("test-id"),
			"name":                    types.StringValue("TestParam"),
			"label":                   types.StringValue("Test Parameter"),
			"help_text":               types.StringValue("Help text"),
			"default_value":           types.StringValue("default_sensitive_value"),
			"default_sensitive_value": types.StringNull(),
			"display_settings":        displaySettings,
		},
	)

	paramList, _ := types.ListValue(
		types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()},
		[]attr.Value{paramObj},
	)

	data := &schemas.StepTemplateTypeResourceModel{
		Parameters: paramList,
	}

	diags := validateStepTemplateParameters(context.Background(), data)

	if !diags.HasError() {
		t.Fatal("expected error for sensitive parameter using default_value")
	}

	found := false
	for _, diag := range diags {
		if diag.Summary() == "Invalid step template parameter configuration" {
			detail := diag.Detail()
			if strings.Contains(detail, "Sensitive") &&
				strings.Contains(detail, "default_value") &&
				strings.Contains(detail, "default_sensitive_value") {
				found = true
				break
			}
		}
	}

	if !found {
		t.Error("expected diagnostic detail to mention Sensitive, default_value, and default_sensitive_value")
	}
}

func TestValidateStepTemplateParameters_NonSensitiveWithSensitiveValue(t *testing.T) {
	displaySettings, _ := types.MapValue(types.StringType, map[string]attr.Value{
		"Octopus.ControlType": types.StringValue("SingleLineText"),
	})

	paramObj, _ := types.ObjectValue(
		schemas.GetStepTemplateParameterTypeAttributes(),
		map[string]attr.Value{
			"id":                      types.StringValue("test-id"),
			"name":                    types.StringValue("TestParam"),
			"label":                   types.StringValue("Test Parameter"),
			"help_text":               types.StringValue("Help text"),
			"default_value":           types.StringNull(),
			"default_sensitive_value": types.StringValue("default_value"),
			"display_settings":        displaySettings,
		},
	)

	paramList, _ := types.ListValue(
		types.ObjectType{AttrTypes: schemas.GetStepTemplateParameterTypeAttributes()},
		[]attr.Value{paramObj},
	)

	data := &schemas.StepTemplateTypeResourceModel{
		Parameters: paramList,
	}

	diags := validateStepTemplateParameters(context.Background(), data)

	if !diags.HasError() {
		t.Fatal("expected error for non-sensitive parameter using default_sensitive_value")
	}

	found := false
	for _, diag := range diags {
		if diag.Summary() == "Invalid step template parameter configuration" {
			detail := diag.Detail()
			if strings.Contains(detail, "Octopus.ControlType") &&
				strings.Contains(detail, "default_sensitive_value") &&
				strings.Contains(detail, "default_value") {
				found = true
				break
			}
		}
	}

	if !found {
		t.Error("expected diagnostic detail to mention Octopus.ControlType, default_sensitive_value, and default_value")
	}
}

func TestValidateStepTemplateParameterDefaultValue(t *testing.T) {
	sensitive := types.MapValueMust(types.StringType, map[string]attr.Value{"Octopus.ControlType": types.StringValue("Sensitive")})
	text := types.MapValueMust(types.StringType, map[string]attr.Value{"Octopus.ControlType": types.StringValue("SingleLineText")})
	unknownControl := types.MapValueMust(types.StringType, map[string]attr.Value{"Octopus.ControlType": types.StringUnknown()})
	none := types.StringNull()

	tests := map[string]struct {
		settings       types.Map
		defaultValue   types.String
		sensitiveValue types.String
		expectedError  string
	}{
		"binding":                              {sensitive, types.StringValue("#{Password}"), none, ""},
		"value containing a binding":           {sensitive, types.StringValue("prefix-#{Password}"), none, ""},
		"unknown value":                        {sensitive, types.StringUnknown(), none, ""},
		"no default":                           {sensitive, none, none, ""},
		"secret":                               {sensitive, none, types.StringValue("secret"), ""},
		"secret with an empty default":         {sensitive, types.StringValue(""), types.StringValue("secret"), ""},
		"literal":                              {sensitive, types.StringValue("secret"), none, "instead of 'default_sensitive_value'"},
		"white space":                          {sensitive, types.StringValue(" "), none, "instead of 'default_sensitive_value'"},
		"binding and secret":                   {sensitive, types.StringValue("#{Password}"), types.StringValue("secret"), "sets both"},
		"binding and empty secret":             {sensitive, types.StringValue("#{Password}"), types.StringValue(""), "sets both"},
		"text control with a secret":           {text, none, types.StringValue("secret"), "has non-sensitive display setting"},
		"unknown control with a secret":        {unknownControl, none, types.StringValue("secret"), ""},
		"unknown control with a literal":       {unknownControl, types.StringValue("literal"), none, ""},
		"unknown settings with a secret":       {types.MapUnknown(types.StringType), none, types.StringValue("secret"), ""},
		"unknown settings with both defaults":  {types.MapUnknown(types.StringType), types.StringValue("a"), types.StringValue("b"), "sets both"},
		"settings without a control, a secret": {types.MapNull(types.StringType), none, types.StringValue("secret"), "has non-sensitive display setting"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			diags := validateStepTemplateParameterDefaultValue(schemas.StepTemplateParameterType{
				Name:                  types.StringValue("Password"),
				DisplaySettings:       test.settings,
				DefaultValue:          test.defaultValue,
				DefaultSensitiveValue: test.sensitiveValue,
			})

			if test.expectedError == "" {
				if diags.HasError() {
					t.Fatalf("expected no error, got: %v", diags)
				}
				return
			}
			if diags.ErrorsCount() != 1 || !strings.Contains(diags[0].Detail(), test.expectedError) {
				t.Fatalf("expected one error containing %q, got: %v", test.expectedError, diags)
			}
		})
	}
}
