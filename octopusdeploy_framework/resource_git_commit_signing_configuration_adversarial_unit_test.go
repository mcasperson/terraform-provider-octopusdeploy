package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// gitCommitSigningStringValidator runs every validator of a string attribute of
// the git commit signing configuration schema over a value, answering whether the
// configuration is accepted. It reads the validators from the schema, so it
// covers the ones the resource actually applies.
func gitCommitSigningStringValidator(t *testing.T, attribute string) func(value types.String) bool {
	t.Helper()
	attributeSchema, ok := schemas.GitCommitSigningConfigurationSchema{}.GetResourceSchema().Attributes[attribute].(resourceSchema.StringAttribute)
	require.True(t, ok, "%s is a string attribute", attribute)
	require.NotEmpty(t, attributeSchema.Validators, "%s has validators", attribute)
	return func(value types.String) bool {
		response := &validator.StringResponse{}
		for _, v := range attributeSchema.Validators {
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(attribute), ConfigValue: value}, response)
		}
		return !response.Diagnostics.HasError()
	}
}

// Octopus reads the bytes of a signing key as ASCII and replaces every character
// it does not know, which corrupts the key and is refused with a message that
// says nothing of the character that caused it. The provider removes the byte
// order mark and the white space a key regularly arrives with, and refuses any
// other character outside ASCII while planning.
func TestGitCommitSigningConfigurationKeyValidator(t *testing.T) {
	key := gitCommitSigningStringValidator(t, "signing_key")

	for _, value := range []string{
		gitCommitSigningFixturePrivateKey,
		"\uFEFF" + gitCommitSigningFixturePrivateKey,
		"  \n" + gitCommitSigningFixturePrivateKey + "\n\t ",
		" \uFEFF -----BEGIN----- ",
		"",
		"not a signing key at all", // refused by Octopus at apply time, not by this validator
	} {
		require.True(t, key(types.StringValue(value)), "%q should be accepted", value)
	}

	for _, value := range []string{
		"-----BEGIN PGP PRIVATE KEY BLOCK-----\ncafé\n-----END PGP PRIVATE KEY BLOCK-----",
		"ключ",
		"line1\nline\u200b2",
		"a\u00a0b",
		"emoji 🌏 key",
	} {
		require.False(t, key(types.StringValue(value)), "%q should be refused", value)
	}

	// A value the configuration leaves out, or that is not yet known, is not
	// refused, and a non-breaking space is white space to the trim, so a key
	// carrying one at its edges is accepted.
	require.True(t, key(types.StringNull()))
	require.True(t, key(types.StringUnknown()))
	require.True(t, key(types.StringValue(" \u00a0"+gitCommitSigningFixturePrivateKey+"\u00a0 ")))
}

// NormalizeGitCommitSigningKey removes the byte order mark and the white space
// around a key, which Octopus reads as ASCII and refuses a key either of them
// hides the `-----BEGIN` line from.
func TestGitCommitSigningNormalizedKey(t *testing.T) {
	require.Equal(t, "", schemas.NormalizeGitCommitSigningKey(""))
	require.Equal(t, "", schemas.NormalizeGitCommitSigningKey("  \t\r\n "))
	require.Equal(t, "", schemas.NormalizeGitCommitSigningKey("\uFEFF"))
	require.Equal(t, "", schemas.NormalizeGitCommitSigningKey(" \uFEFF "))
	require.Equal(t, "key", schemas.NormalizeGitCommitSigningKey("key"))
	require.Equal(t, "key", schemas.NormalizeGitCommitSigningKey("\uFEFFkey"))
	require.Equal(t, "key", schemas.NormalizeGitCommitSigningKey("  \nkey\n  "))
	require.Equal(t, "key", schemas.NormalizeGitCommitSigningKey(" \uFEFF key "))
	require.Equal(t, "line1\nline2", schemas.NormalizeGitCommitSigningKey("line1\nline2"))
}

// gitCommitSigningExpiredKeyWarning answers a warning for a key Octopus reports
// as expired, and only for one: Octopus accepts an expired key and stores it,
// and fails every commit it writes back to version control while it holds one.
func TestGitCommitSigningExpiredKeyWarning(t *testing.T) {
	for _, test := range []struct {
		expires *string
		warns   bool
	}{
		{nil, false},
		{gitCommitSigningStringPointer(""), false},
		{gitCommitSigningStringPointer("2020-06-01T00:00:00.000+00:00"), true},
		{gitCommitSigningStringPointer("2020-06-01T00:00:00Z"), true},
		{gitCommitSigningStringPointer("2099-06-01T00:00:00.000+00:00"), false},
		{gitCommitSigningStringPointer("not a date"), false},
	} {
		_, _, warns := gitCommitSigningExpiredKeyWarning(&gitCommitSigningConfiguration{Expires: test.expires})
		require.Equal(t, test.warns, warns, "expires %v", test.expires)
	}

	summary, detail, ok := gitCommitSigningExpiredKeyWarning(&gitCommitSigningConfiguration{
		Expires: gitCommitSigningStringPointer("2020-06-01T00:00:00.000+00:00"),
	})
	require.True(t, ok)
	require.Contains(t, summary, "expired")
	require.Contains(t, detail, "2020-06-01T00:00:00.000+00:00")
	require.Contains(t, detail, "PGP signing key has expired")
}

// gitCommitSigningTrailerFlag answers the trailer flag a write carries. A flag
// the configuration names is the flag written, without a read of the instance,
// and a flag the configuration leaves out carries the flag the instance holds
// rather than a value of the provider's own.
func TestGitCommitSigningTrailerFlag(t *testing.T) {
	ctx := context.Background()

	for name, test := range map[string]struct {
		held      string
		planned   types.Bool
		want      bool
		wantReads int
	}{
		"a flag the configuration names is written without reading the instance": {
			held: `{"AddCoAuthorTrailer":false}`, planned: types.BoolValue(true), want: true, wantReads: 0,
		},
		"a flag the configuration names false is written false": {
			held: `{"AddCoAuthorTrailer":true}`, planned: types.BoolValue(false), want: false, wantReads: 0,
		},
		"a flag left out carries the flag the instance holds": {
			held: `{"AddCoAuthorTrailer":false}`, planned: types.BoolUnknown(), want: false, wantReads: 1,
		},
		"so does a flag that is null": {
			held: `{"AddCoAuthorTrailer":true}`, planned: types.BoolNull(), want: true, wantReads: 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var reads int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == gitCommitSigningConfigurationPath() {
					reads++
					_, _ = fmt.Fprint(w, test.held)
					return
				}
				_, _ = w.Write([]byte(approvalRuleServerSetup))
			}))
			t.Cleanup(server.Close)

			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(ctx).Errors())

			flag, err := gitCommitSigningTrailerFlag(config.Client, &schemas.GitCommitSigningConfigurationResourceModel{
				AddCoAuthorTrailer: test.planned,
			})

			require.NoError(t, err)
			require.Equal(t, test.want, flag)
			require.Equal(t, test.wantReads, reads)
		})
	}
}

// Delete drops the key this resource wrote and leaves every other key alone, so
// the PUT it makes carries the key to drop and the flag the instance holds, and
// the warning it gives names a key it never wrote.
func TestGitCommitSigningDeleteDropsTheKeyItWrote(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GitCommitSigningConfigurationSchema{}.GetResourceSchema()
	nullRaw := tftypes.NewValue(schema.Type().TerraformType(ctx), nil)

	for name, test := range map[string]struct {
		held     string
		stateKey types.String
		puts     int
		warnings int
		wantFlag bool
	}{
		"a key this resource wrote is dropped, and the held flag is written back": {
			held:     `{"AddCoAuthorTrailer":false,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			stateKey: types.StringValue(gitCommitSigningFixturePrivateKey),
			puts:     1, wantFlag: false,
		},
		"a padded key is still the key this resource wrote": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			stateKey: types.StringValue(" \uFEFF\n" + gitCommitSigningFixturePrivateKey + " "),
			puts:     1, wantFlag: true,
		},
		"a key this resource never wrote is left alone": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			stateKey: types.StringNull(),
			warnings: 1,
		},
		"an instance that holds no key": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":false}`,
			stateKey: types.StringNull(),
		},
		"a key the configuration named empty is already gone": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			stateKey: types.StringValue(""),
			warnings: 1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			var bodies []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPut {
					body, _ := io.ReadAll(r.Body)
					bodies = append(bodies, string(body))
					_, _ = fmt.Fprint(w, test.held)
					return
				}
				if r.URL.Path == gitCommitSigningConfigurationPath() {
					_, _ = fmt.Fprint(w, test.held)
					return
				}
				_, _ = w.Write([]byte(approvalRuleServerSetup))
			}))
			t.Cleanup(server.Close)

			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(ctx).Errors())

			state := tfsdk.State{Schema: schema, Raw: nullRaw}
			require.Empty(t, state.Set(ctx, &schemas.GitCommitSigningConfigurationResourceModel{
				AddCoAuthorTrailer: types.BoolValue(true),
				SigningKey:         test.stateKey,
			}))

			response := &frameworkresource.DeleteResponse{}
			(&gitCommitSigningConfigurationResource{Config: config}).Delete(ctx,
				frameworkresource.DeleteRequest{State: state}, response)

			require.Empty(t, response.Diagnostics.Errors())
			require.Len(t, response.Diagnostics.Warnings(), test.warnings)
			require.Len(t, bodies, test.puts)

			if test.puts == 1 {
				var sent gitCommitSigningConfiguration
				require.NoError(t, json.Unmarshal([]byte(bodies[0]), &sent))
				// The flag the instance holds is the one written back, not
				// the flag the state holds: the destroy is told nothing of a
				// flag it should change.
				require.Equal(t, test.wantFlag, sent.AddCoAuthorTrailer)
				require.NotNil(t, sent.SigningKey)
				require.False(t, sent.SigningKey.HasValue)
				require.Nil(t, sent.SigningKey.NewValue)
			}

			if test.warnings == 1 {
				require.Contains(t, response.Diagnostics.Warnings()[0].Summary(), "did not write")
			}
		})
	}
}

// The first apply of a resource writes over the signing key and the trailer flag
// the portal or another client last wrote, with nothing in the plan saying so,
// so the plan warns about it. Octopus never reports a private key, so the plan
// cannot say whether the key it writes is the key the instance already holds.
func TestGitCommitSigningModifyPlanWarnsBeforeItReplacesWhatTheInstanceHolds(t *testing.T) {
	ctx := context.Background()
	schema := schemas.GitCommitSigningConfigurationSchema{}.GetResourceSchema()
	nullRaw := tftypes.NewValue(schema.Type().TerraformType(ctx), nil)

	for name, test := range map[string]struct {
		held     string
		key      types.String
		trailer  types.Bool
		update   bool
		warnings int
		wants    []string
	}{
		"the instance holds nothing": {
			held: `{"AddCoAuthorTrailer":true}`, key: types.StringValue(gitCommitSigningFixturePrivateKey), trailer: types.BoolValue(true),
		},
		"the key is replaced": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			key:      types.StringValue(gitCommitSigningFixturePrivateKey),
			trailer:  types.BoolValue(true),
			warnings: 1, wants: []string{"replace signing_key"},
		},
		"the key is cleared": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			key:      types.StringValue(""),
			warnings: 1, wants: []string{"clear signing_key"},
		},
		"a key of nothing but white space is cleared": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			key:      types.StringValue("  \n "),
			warnings: 1, wants: []string{"clear signing_key"},
		},
		"the key the instance holds is kept": {
			held: `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			key:  types.StringNull(),
		},
		"a key that is not known is skipped": {
			held: `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			key:  types.StringUnknown(),
		},
		"the flag is replaced": {
			held:     `{"AddCoAuthorTrailer":true}`,
			key:      types.StringNull(),
			trailer:  types.BoolValue(false),
			warnings: 1, wants: []string{"add_co_author_trailer"},
		},
		"the flag the instance holds is kept": {
			held:    `{"AddCoAuthorTrailer":true}`,
			key:     types.StringNull(),
			trailer: types.BoolValue(true),
		},
		"a flag that is not known is skipped": {
			held:    `{"AddCoAuthorTrailer":true}`,
			key:     types.StringNull(),
			trailer: types.BoolUnknown(),
		},
		"a flag that is null is skipped": {
			held:    `{"AddCoAuthorTrailer":true}`,
			key:     types.StringNull(),
			trailer: types.BoolNull(),
		},
		"the key and the flag are replaced together": {
			held:     `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			key:      types.StringValue(gitCommitSigningFixturePrivateKey),
			trailer:  types.BoolValue(false),
			warnings: 1, wants: []string{"signing_key", "add_co_author_trailer"},
		},
		"an update plans against the state and needs no warning": {
			held:    `{"AddCoAuthorTrailer":true,"HasSigningKey":true,"KeyId":"94769E8CB6008934"}`,
			key:     types.StringValue(gitCommitSigningFixturePrivateKey),
			trailer: types.BoolValue(false),
			update:  true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := gitCommitSigningHeldServer(t, test.held)
			config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
			require.Empty(t, config.SetOctopus(ctx).Errors())

			plan := tfsdk.Plan{Schema: schema, Raw: nullRaw}
			require.Empty(t, plan.Set(ctx, &schemas.GitCommitSigningConfigurationResourceModel{
				SigningKey:         test.key,
				AddCoAuthorTrailer: test.trailer,
			}))

			state := tfsdk.State{Schema: schema, Raw: nullRaw}
			if test.update {
				require.Empty(t, state.Set(ctx, &schemas.GitCommitSigningConfigurationResourceModel{
					AddCoAuthorTrailer: types.BoolValue(true),
				}))
			}

			response := frameworkresource.ModifyPlanResponse{Plan: plan}
			(&gitCommitSigningConfigurationResource{Config: config}).ModifyPlan(ctx,
				frameworkresource.ModifyPlanRequest{Plan: plan, State: state}, &response)

			require.Empty(t, response.Diagnostics.Errors())
			require.Len(t, response.Diagnostics.Warnings(), test.warnings)
			if test.warnings == 1 {
				detail := response.Diagnostics.Warnings()[0].Detail()
				for _, want := range test.wants {
					require.Contains(t, detail, want)
				}
			}
		})
	}
}
