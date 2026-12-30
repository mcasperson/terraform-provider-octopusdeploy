package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestParentEnvironmentNameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"my parent env":         "none",
		"parent-env":            "none",
		"parent.env":            "none",
		"parent.env-1":          "none",
		"all":                   "none", // not reserved for parent environments, unlike machine proxies
		"ALL":                   "none",
		strings.Repeat("x", 50): "none",
		"":                      "Invalid Parent Environment Name",
		"   ":                   "Invalid Parent Environment Name",
		"\n":                    "Invalid Parent Environment Name",
		" prod":                 "Invalid Parent Environment Name",
		"prod ":                 "Invalid Parent Environment Name",
		strings.Repeat("x", 51): "Invalid Parent Environment Name",
		"prod/env":              "Invalid Parent Environment Name",
		"prod{env}":             "Invalid Parent Environment Name",
		`prod\env`:              "Invalid Parent Environment Name",
		"prod:env":              "Invalid Parent Environment Name",
		`prod"env`:              "Invalid Parent Environment Name",
		"prod*env":              "Invalid Parent Environment Name",
		"prod?env":              "Invalid Parent Environment Name",
		"prod|env":              "Invalid Parent Environment Name",
		"prod<env>":             "Invalid Parent Environment Name",
		"prod\x00env":           "Invalid Parent Environment Name",
		"prod\nenv":             "Invalid Parent Environment Name",
		".":                     "Invalid Parent Environment Name",
		"..":                    "Invalid Parent Environment Name",
		"...":                   "Invalid Parent Environment Name",
		". . .":                 "Invalid Parent Environment Name",
	} {
		resp := &validator.StringResponse{}
		parentEnvironmentNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	parentEnvironmentNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	parentEnvironmentNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestParentEnvironmentDescriptionValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"a description":            "none",
		strings.Repeat("x", 10240): "none",
		"":                         "none", // left out; the attribute is optional
		" desc":                    "Invalid Parent Environment Description",
		"desc ":                    "Invalid Parent Environment Description",
		strings.Repeat("x", 10241): "Invalid Parent Environment Description",
	} {
		resp := &validator.StringResponse{}
		parentEnvironmentDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	resp := &validator.StringResponse{}
	parentEnvironmentDescriptionValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("description"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestParentEnvironmentSlugValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"my-parent-env":          "none",
		"prod":                   "none",
		"":                       "none", // left out; Octopus derives one from the name
		strings.Repeat("a", 210): "none",
		" prod":                  "Invalid Parent Environment Slug",
		"prod ":                  "Invalid Parent Environment Slug",
		"Prod":                   "Invalid Parent Environment Slug",
		"prod_env":               "Invalid Parent Environment Slug",
		"prod-env-":              "Invalid Parent Environment Slug",
		"-prod":                  "Invalid Parent Environment Slug",
		"prod--env":              "Invalid Parent Environment Slug",
		strings.Repeat("a", 211): "Invalid Parent Environment Slug",
	} {
		resp := &validator.StringResponse{}
		parentEnvironmentSlugValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("slug"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	resp := &validator.StringResponse{}
	parentEnvironmentSlugValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("slug"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	parentEnvironmentSlugValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("slug"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}
