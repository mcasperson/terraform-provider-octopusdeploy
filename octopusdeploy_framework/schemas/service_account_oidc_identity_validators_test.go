package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestOIDCIssuerValidator(t *testing.T) {
	for name, test := range map[string]struct {
		value string
		valid bool
	}{
		"plain https":           {"https://issuer.example.com", true},
		"uppercase scheme/host": {"HTTPS://ISSUER.EXAMPLE.COM", true},
		"non-default port":      {"https://issuer.example.com:8443", true},
		"path":                  {"https://issuer.example.com/oidc", true},
		"http":                  {"http://issuer.example.com", false},
		"ftp":                   {"ftp://issuer.example.com", false},
		"not a uri":             {"not-a-url", false},
		"no host":               {"https://", false},
		"padded":                {" https://issuer.example.com ", false},
		"userinfo":              {"https://user:pass@issuer.example.com", false},
		"query":                 {"https://issuer.example.com?x=1", false},
		"fragment":              {"https://issuer.example.com#frag", false},
		"port zero":             {"https://issuer.example.com:0", false},
		"port too large":        {"https://issuer.example.com:99999", false},
		"control":               {"https://issuer.example.com\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			var resp validator.StringResponse
			oidcIssuerValidator{}.ValidateString(context.Background(),
				validator.StringRequest{Path: path.Root("issuer"), ConfigValue: types.StringValue(test.value)}, &resp)
			if test.valid {
				require.Empty(t, resp.Diagnostics)
			} else {
				require.Len(t, resp.Diagnostics, 1)
			}
		})
	}
}

func TestOIDCSubjectAndAudienceValidators(t *testing.T) {
	for name, test := range map[string]struct {
		value string
		valid bool
	}{
		"pattern":       {"repo:org/repo:*", true},
		"wildcard only": {"***", false},
		"blank":         {" ", false},
		"padded":        {"repo:org/repo:* ", false},
		"control":       {"repo:org/repo:*\n", false},
	} {
		t.Run("subject/"+name, func(t *testing.T) {
			var resp validator.StringResponse
			oidcSubjectValidator{}.ValidateString(context.Background(),
				validator.StringRequest{Path: path.Root("subject"), ConfigValue: types.StringValue(test.value)}, &resp)
			if test.valid {
				require.Empty(t, resp.Diagnostics)
			} else {
				require.Len(t, resp.Diagnostics, 1)
			}
		})
	}
	for name, test := range map[string]struct {
		value string
		valid bool
	}{
		"empty": {"", true}, "plain": {"oidc", true}, "blank": {" ", false}, "padded": {" oidc", false},
	} {
		t.Run("audience/"+name, func(t *testing.T) {
			var resp validator.StringResponse
			oidcAudienceValidator{}.ValidateString(context.Background(),
				validator.StringRequest{Path: path.Root("audience"), ConfigValue: types.StringValue(test.value)}, &resp)
			if test.valid {
				require.Empty(t, resp.Diagnostics)
			} else {
				require.Len(t, resp.Diagnostics, 1)
			}
		})
	}
}

func TestOIDCClaimValidators(t *testing.T) {
	for name, value := range map[string]string{"plain": "ref", "reserved": "iss", "reserved upper": "ISS", "padded": " ref", "blank": " "} {
		t.Run("claim/"+name, func(t *testing.T) {
			var resp validator.StringResponse
			oidcClaimValidator{}.ValidateString(context.Background(),
				validator.StringRequest{Path: path.Root("claim"), ConfigValue: types.StringValue(value)}, &resp)
			if name == "plain" {
				require.Empty(t, resp.Diagnostics)
			} else {
				require.Len(t, resp.Diagnostics, 1)
			}
		})
	}
	for name, values := range map[string][]string{
		"plain": {"main"}, "duplicate": {"main", "main"}, "padded": {" main"}, "control": {"main\n"},
		// Duplicates are refused by oidcClaimConditionsValidator, not here.
	} {
		t.Run("values/"+name, func(t *testing.T) {
			var resp validator.ListResponse
			elems := make([]attr.Value, len(values))
			for i, v := range values {
				elems[i] = types.StringValue(v)
			}
			oidcClaimValuesValidator{}.ValidateList(context.Background(),
				validator.ListRequest{Path: path.Root("values"), ConfigValue: types.ListValueMust(types.StringType, elems)}, &resp)
			if name == "plain" || name == "duplicate" {
				require.Empty(t, resp.Diagnostics)
			} else {
				require.Len(t, resp.Diagnostics, 1)
			}
		})
	}
}

func TestOIDCClaimConditionsValidatorDuplicates(t *testing.T) {
	condition := func(claim string, values ...string) OIDCClaimConditionModel {
		return OIDCClaimConditionModel{
			Claim: types.StringValue(claim),
			Values: types.ListValueMust(types.StringType, func() []attr.Value {
				out := make([]attr.Value, len(values))
				for i, v := range values {
					out[i] = types.StringValue(v)
				}
				return out
			}()),
		}
	}
	for name, test := range map[string]struct {
		conditions []OIDCClaimConditionModel
		valid      bool
	}{
		"distinct claims":     {[]OIDCClaimConditionModel{condition("ref", "main"), condition("environment", "prod")}, true},
		"repeated claim":      {[]OIDCClaimConditionModel{condition("ref", "main"), condition("ref", "dev")}, false},
		"repeated claim case": {[]OIDCClaimConditionModel{condition("Ref", "main"), condition("ref", "dev")}, false},
		"repeated value":      {[]OIDCClaimConditionModel{condition("ref", "main", "main")}, false},
	} {
		t.Run(name, func(t *testing.T) {
			list, diags := types.ListValueFrom(context.Background(), OIDCClaimConditionObjectType(), test.conditions)
			require.False(t, diags.HasError())
			var resp validator.ListResponse
			oidcClaimConditionsValidator{}.ValidateList(context.Background(),
				validator.ListRequest{Path: path.Root("claim_conditions"), ConfigValue: list}, &resp)
			if test.valid {
				require.Empty(t, resp.Diagnostics)
			} else {
				require.Len(t, resp.Diagnostics, 1)
			}
		})
	}
}
