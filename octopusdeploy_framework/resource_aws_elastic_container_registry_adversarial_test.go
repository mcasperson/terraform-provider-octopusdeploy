package octopusdeploy_framework

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const (
	ecrFeedType = "octopusdeploy_aws_elastic_container_registry"
	ecrKeys     = "region = \"us-east-1\"\naccess_key = \"AKIA\"\nsecret_key = \"s3cr3tvalue\"\n"
	ecrRole     = "arn:aws:iam::123456789012:role/ecr"
	ecrOidc     = "region = \"us-east-1\"\noidc_authentication = { role_arn = \"" + ecrRole + "\" }\n"
)

func ecrFeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", ecrFeedType, name, body)
}

// ecrFeedMode checks which credentials Octopus holds: "key", "oidc" or "worker".
func ecrFeedMode(t *testing.T, id *string, expected string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		document := feedDocument(t, *id, nil)
		secret, _ := document["SecretKey"].(map[string]any)
		mode := "none"
		switch {
		case document["UseMachineCredentials"] == true:
			mode = "worker"
		case document["OidcAuthentication"] != nil && document["AccessKey"] == nil && secret == nil:
			mode = "oidc"
		case document["OidcAuthentication"] == nil && document["AccessKey"] == "AKIA" && secret["HasValue"] == true:
			mode = "key"
		}
		if mode != expected {
			return fmt.Errorf("Octopus uses the credentials %q, not %q: %v", mode, expected, document)
		}
		return nil
	}
}

// Each of these edits in Octopus made the refresh fail, so nothing could be planned, applied or destroyed.
func TestAccEcrFeedChangedCredentialsArePlannedAgain(t *testing.T) {
	t.Parallel()
	for label, test := range map[string]struct {
		body, mode string
		change     func(map[string]any)
	}{
		"secret removed":              {ecrKeys, "key", func(d map[string]any) { d["SecretKey"] = map[string]any{"HasValue": false} }},
		"worker credentials for key":  {ecrKeys, "key", func(d map[string]any) { d["UseMachineCredentials"] = true }},
		"worker credentials for OIDC": {ecrOidc, "oidc", func(d map[string]any) { d["UseMachineCredentials"] = true }},
	} {
		t.Run(label, func(t *testing.T) {
			name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
			var id string
			config := ecrFeedHCL(name, test.body)
			feedTest(t, name,
				resource.TestStep{Config: config, Check: feedStringID(ecrFeedType, &id)},
				resource.TestStep{
					PreConfig:        func() { feedDocument(t, id, test.change) },
					Config:           config,
					ConfigPlanChecks: feedAction(ecrFeedType, plancheck.ResourceActionUpdate),
					Check:            ecrFeedMode(t, &id, test.mode),
				},
			)
		})
	}
}

// A feed that uses the credentials of the worker could not be imported.
func TestAccEcrFeedImportsWorkerCredentials(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feed := feeds.NewFeedResource(name, feeds.FeedTypeAwsElasticContainerRegistry)
	feed.Region, feed.UseMachineCredentials = "us-east-1", true
	id := addEcrFeed(t, feed)
	feedTest(t, name,
		resource.TestStep{Config: ecrFeedHCL(name, ecrKeys), ResourceName: ecrFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		resource.TestStep{Config: ecrFeedHCL(name, ecrKeys), ConfigPlanChecks: feedAction(ecrFeedType, plancheck.ResourceActionUpdate), Check: ecrFeedMode(t, &id, "key")},
	)
}

func addEcrFeed(t *testing.T, feed *feeds.FeedResource) string {
	t.Helper()
	created, err := newclient.Add[feeds.FeedResource](octoClient, awsElasticContainerRegistryFeedTemplate, octoClient.GetSpaceID(), feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

// The plan of an imported feed has no secret when the configuration ignores changes to it, and no update worked.
func TestAccEcrFeedKeepsASecretItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feed := feeds.NewFeedResource(name, feeds.FeedTypeAwsElasticContainerRegistry)
	feed.Region, feed.AccessKey, feed.SecretKey = "us-east-1", "AKIA", core.NewSensitiveValue("s")
	id := addEcrFeed(t, feed)
	ignore := "lifecycle {\n ignore_changes = [secret_key]\n}\n"
	refused := regexp.MustCompile(`new\s+access\s+key\s+has\s+no\s+secret`)

	feedTest(t, name,
		resource.TestStep{Config: ecrFeedHCL(name, ecrKeys+ignore), ResourceName: ecrFeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		resource.TestStep{Config: ecrFeedHCL(name+"2", ecrKeys+ignore), Check: ecrFeedMode(t, &id, "key")},
		resource.TestStep{Config: ecrFeedHCL(name, strings.Replace(ecrKeys, "AKIA", "OTHER", 1)+ignore), ExpectError: refused},
		resource.TestStep{
			// The access key is only known during the apply.
			Config:      "resource \"terraform_data\" \"key\" {\n input = \"OTHER\"\n}\n" + ecrFeedHCL(name, strings.Replace(ecrKeys, `"AKIA"`, "terraform_data.key.output", 1)+ignore),
			ExpectError: refused,
		},
		resource.TestStep{Config: ecrFeedHCL(name, ecrKeys), Check: ecrFeedMode(t, &id, "key")},
	)
}

// Octopus stored a secret that it never uses.
func TestAccEcrFeedDoesNotStoreAnUnusedSecret(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	feedTest(t, name, resource.TestStep{
		Config: ecrFeedHCL(name, ecrOidc+`secret_key = "s"`),
		Check:  resource.ComposeTestCheckFunc(feedStringID(ecrFeedType, &id), func(s *terraform.State) error { return ecrFeedMode(t, &id, "oidc")(s) }),
	})
}

// A session duration that the configuration leaves out was reset by an unrelated update, without appearing in a plan.
func TestAccEcrFeedShowsAChangedSessionDuration(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	var id string
	config := ecrFeedHCL(name, ecrOidc)
	feedTest(t, name,
		resource.TestStep{Config: config, Check: feedStringID(ecrFeedType, &id)},
		resource.TestStep{
			PreConfig: func() {
				feedDocument(t, id, func(d map[string]any) { d["OidcAuthentication"].(map[string]any)["SessionDuration"] = "43200" })
			},
			Config:           config,
			ConfigPlanChecks: feedAction(ecrFeedType, plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(ecrFeedType+".test", "oidc_authentication.session_duration", "3600"),
		},
	)
}

// Each of these was stored although it can't work, failed after the feed was created, or was only refused by the apply.
func TestAccEcrFeedRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	oidc := func(attributes string) string {
		return "region = \"us-east-1\"\noidc_authentication = {\n" + attributes + "\n}\n"
	}
	role := "role_arn = \"" + ecrRole + "\"\n"
	var steps []resource.TestStep
	for body, message := range map[string]string{
		"region = \"us-east-1\"":                                         `registry\s+has\s+no\s+credentials`,
		"region = \"us-east-1\"\nsecret_key = \"s\"":                     `registry\s+has\s+no\s+credentials`,
		"region = \"us-east-1\"\naccess_key = \"a\"":                     `secret_key\s+is\s+required`,
		"region = \"us-east-1\"\naccess_key = \"a\"\nsecret_key = \" \"": `secret_key\s+is\s+required`,
		"region = \"us-east-1\"\naccess_key = \" \"\nsecret_key = \"s\"": `must\s+not\s+be\s+blank`,
		ecrOidc + "access_key = \" \"\nsecret_key = \"s\"":               `must\s+not\s+be\s+blank`,
		strings.Replace(ecrKeys, "us-east-1", " us-east-1", 1):           `name\s+of\s+an\s+AWS\s+region`,
		strings.Replace(ecrKeys, "us-east-1", "https://example.org/", 1): `name\s+of\s+an\s+AWS\s+region`,
		oidc(""):                             `"?role_arn"?\s+is\s+required`,
		oidc(`role_arn = " "`):               `must\s+not\s+be\s+blank`,
		oidc(role + `session_duration = ""`): `must\s+not\s+be\s+blank`,
		oidc(role + `subject_keys = [null]`): `must\s+not\s+contain\s+null`,
		ecrKeys + `package_acquisition_location_options = ["Server"]`: `package\s+acquisition\s+locations`,
		ecrKeys + `package_acquisition_location_options = [null]`:     `package\s+acquisition\s+locations`,
	} {
		steps = append(steps, resource.TestStep{Config: ecrFeedHCL(name, body), PlanOnly: true, ExpectError: regexp.MustCompile(message)})
	}
	steps = append(steps, resource.TestStep{
		Config: ecrFeedHCL(name, ecrKeys+`package_acquisition_location_options = ["ExecutionTarget", "NotAcquired"]`),
	})
	feedTest(t, name, steps...)
}

// Octopus answers a trimmed access key, but a create stores the one that was sent, and AWS refuses that.
func TestEcrFeedSendsATrimmedAccessKey(t *testing.T) {
	feed, err := createAwsElasticContainerRegistryResourceFromData(&schemas.AwsElasticContainerRegistryFeedTypeResourceModel{
		Name: types.StringValue("n"), AccessKey: types.StringValue(" AKIA\n"), SecretKey: types.StringValue("s"),
	})
	require.NoError(t, err)
	require.Equal(t, "AKIA", feed.AccessKey)
}

func TestEcrFeedCredentialDiagnostics(t *testing.T) {
	ctx := context.Background()
	schema := schemas.AwsElasticContainerRegistrySchema{}.GetResourceSchema()
	oidcType := schema.Attributes["oidc_authentication"].GetType().(types.ObjectType)
	oidc := types.ObjectValueMust(oidcType.AttrTypes, map[string]attr.Value{
		"session_duration": types.StringNull(), "audience": types.StringNull(), "role_arn": types.StringValue(ecrRole), "subject_keys": types.ListNull(types.StringType),
	})
	noOidc, unknownOidc := types.ObjectNull(oidcType.AttrTypes), types.ObjectUnknown(oidcType.AttrTypes)
	null, unknown, value := types.StringNull(), types.StringUnknown(), types.StringValue("s3cr3tvalue")

	for label, test := range map[string]struct {
		accessKey, secretKey types.String
		oidc                 types.Object
		errors, warnings     int
	}{
		"key":                          {value, value, noOidc, 0, 0},
		"OIDC":                         {null, null, oidc, 0, 0},
		"key and OIDC":                 {value, value, oidc, 0, 1},
		"secret and OIDC":              {null, value, oidc, 0, 1},
		"empty secret and OIDC":        {null, types.StringValue(""), oidc, 0, 0},
		"nothing":                      {null, null, noOidc, 1, 0},
		"no secret":                    {value, null, noOidc, 1, 0},
		"unknown key":                  {unknown, null, noOidc, 0, 0},
		"unknown secret":               {value, unknown, noOidc, 0, 0},
		"unknown OIDC":                 {null, null, unknownOidc, 0, 0},
		"unknown OIDC next to a key":   {value, value, unknownOidc, 0, 0},
		"unknown secret next to OIDC":  {null, unknown, oidc, 0, 0},
		"unknown OIDC next to nothing": {null, value, unknownOidc, 0, 0},
	} {
		t.Run(label, func(t *testing.T) {
			state := tfsdk.State{Schema: schema, Raw: tftypes.NewValue(schema.Type().TerraformType(ctx), nil)}
			require.Empty(t, state.SetAttribute(ctx, path.Root("access_key"), test.accessKey))
			require.Empty(t, state.SetAttribute(ctx, path.Root("secret_key"), test.secretKey))
			require.Empty(t, state.SetAttribute(ctx, path.Root("oidc_authentication"), test.oidc))

			var resp frameworkresource.ValidateConfigResponse
			(&awsElasticContainerRegistryFeedTypeResource{}).ValidateConfig(ctx, frameworkresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: schema, Raw: state.Raw}}, &resp)
			require.Equal(t, [2]int{test.errors, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, resp.Diagnostics)
		})
	}
}

func TestEcrFeedOidcWarnings(t *testing.T) {
	attributes := schemas.AwsElasticContainerRegistrySchema{}.GetResourceSchema().Attributes["oidc_authentication"].(resourceSchema.SingleNestedAttribute).Attributes
	for _, test := range []struct {
		attribute, value string
		warnings         int
	}{
		{"role_arn", ecrRole, 0},
		{"role_arn", "arn:aws-us-gov:iam::123456789012:role/path/ecr", 0},
		{"role_arn", "arn:aws-cn:iam::123456789012:role/ecr", 0},
		{"role_arn", "ecr", 1},
		{"role_arn", ecrRole + "\n", 1},
		{"role_arn", "arn:aws:iam::123456789012:user/ecr", 1},
		{"session_duration", "900", 0},
		{"session_duration", "43200", 0},
		{"session_duration", "899", 1},
		{"session_duration", "43201", 1},
		{"session_duration", "1h", 1},
		{"session_duration", "3600 ", 1},
	} {
		resp := validator.StringResponse{}
		for _, v := range attributes[test.attribute].(resourceSchema.StringAttribute).Validators {
			v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(test.value)}, &resp)
		}
		require.Equal(t, [2]int{0, test.warnings}, [2]int{resp.Diagnostics.ErrorsCount(), resp.Diagnostics.WarningsCount()}, test.value)
	}

	for keys, expected := range map[string]string{
		"":              "",
		"space":         "",
		"feed,space":    "",
		"Feed,space":    "names only space.",
		"project":       "names space and feed, which it uses when no key is valid.",
		"space,project": "names only space.",
	} {
		elements := []attr.Value{}
		if keys != "" {
			for _, key := range strings.Split(keys, ",") {
				elements = append(elements, types.StringValue(key))
			}
		}
		resp := validator.ListResponse{}
		for _, v := range attributes["subject_keys"].(resourceSchema.ListAttribute).Validators {
			v.ValidateList(context.Background(), validator.ListRequest{ConfigValue: types.ListValueMust(types.StringType, elements)}, &resp)
		}
		require.Equal(t, 0, resp.Diagnostics.ErrorsCount(), keys)
		if expected == "" {
			require.Empty(t, resp.Diagnostics, keys)
			continue
		}
		require.Equal(t, 1, resp.Diagnostics.WarningsCount(), keys)
		require.Contains(t, resp.Diagnostics[0].Detail(), expected, keys)
	}
}
