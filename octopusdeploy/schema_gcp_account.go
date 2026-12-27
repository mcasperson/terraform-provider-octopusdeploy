package octopusdeploy

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandGoogleCloudPlatformAccount(d *schema.ResourceData) (*accounts.GoogleCloudPlatformAccount, error) {
	name := d.Get("name").(string)
	jsonKey := core.NewSensitiveValue(d.Get("json_key").(string))

	account, err := accounts.NewGoogleCloudPlatformAccount(name, jsonKey)
	if err != nil {
		// the client answers a nil account for values it refuses
		return nil, err
	}
	account.ID = d.Id()

	if v, ok := d.GetOk("description"); ok {
		account.Description = v.(string)
	}

	if v, ok := d.GetOk("environments"); ok {
		account.EnvironmentIDs = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("space_id"); ok {
		account.SpaceID = v.(string)
	}

	if v, ok := d.GetOk("tenanted_deployment_participation"); ok {
		account.TenantedDeploymentMode = core.TenantedDeploymentMode(v.(string))
	}

	if v, ok := d.GetOk("tenant_tags"); ok {
		account.TenantTags = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("tenants"); ok {
		account.TenantIDs = getSliceFromTerraformTypeList(v)
	}

	return account, nil
}

func getGoogleCloudPlatformAccountSchema() map[string]*schema.Schema {
	attributes := getScopedAccountSchema("GCP")
	attributes["json_key"] = &schema.Schema{
		Description:      "The base64 encoding of the Google Cloud service account key file, which is what Octopus stores and what the account test decodes. Raw JSON is stored too, and every use of the account then fails, so the plan warns about a value that is not base64 of a JSON key. Octopus never returns it, so an import does not read it, and a key that is changed in Octopus does not show in the plan. Every update writes the key that Terraform knows. After an import with `ignore_changes` for the key, an update keeps the one in Octopus. It can't be blank or a date and time, such as `2024-01-01T00:00:00Z`, which Octopus stores in another form. Octopus does not check the key when it saves the account.",
		Required:         true,
		Sensitive:        true,
		Type:             schema.TypeString,
		ValidateDiagFunc: validateAll(refuseBlankText, warnAboutGoogleCloudPlatformKey),
	}
	return attributes
}

// planGoogleCloudPlatformAccount repeats the checks of the schema while planning, and plans
// the tenants and the mode that Octopus is going to hold.
func planGoogleCloudPlatformAccount(d *schema.ResourceDiff) error {
	if key := configuredValue(d.GetRawConfig(), "json_key"); key.IsKnown() && !key.IsNull() {
		if err := checkGoogleCloudPlatformKey(key.AsString()); err != nil {
			return err
		}
	}
	return planAccountScope(d)
}

// checkGoogleCloudPlatformAccount repeats the checks of the plan with the values that are
// only known during the apply.
func checkGoogleCloudPlatformAccount(d *schema.ResourceData, account *accounts.GoogleCloudPlatformAccount) error {
	if err := checkGoogleCloudPlatformKey(d.Get("json_key").(string)); err != nil {
		return err
	}
	return checkAccountTenantedMode(d.GetRawConfig(), account)
}

// checkGoogleCloudPlatformKey refuses a key that Octopus stores in another form. It does not
// name the attribute in the error, because Terraform would print the line of the
// configuration with the key.
func checkGoogleCloudPlatformKey(key string) error {
	if octopusDate.MatchString(key) {
		return fmt.Errorf("the json_key looks like a date and time, and Octopus stores such a text in another form: write the base64 encoding of the key file")
	}
	return nil
}

// keepUnknownGoogleCloudPlatformKey keeps the key stored in Octopus when neither the
// configuration nor the state knows one, such as after an import with ignore_changes.
// Octopus refuses a write that clears the key, so an empty one has to be sent as "keep".
func keepUnknownGoogleCloudPlatformKey(account *accounts.GoogleCloudPlatformAccount) {
	if account.JsonKey == nil || !account.JsonKey.HasValue || account.JsonKey.NewValue == nil {
		account.JsonKey = &core.SensitiveValue{HasValue: true}
	}
}

// warnAboutGoogleCloudPlatformKey reports a key that Octopus stores and cannot use. It does
// not name the attribute in the diagnostic, because Terraform would print the line of the
// configuration with the key.
func warnAboutGoogleCloudPlatformKey(value interface{}, _ cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	text = strings.TrimSpace(text)
	if !ok || text == "" {
		return nil
	}
	detail := "Octopus stores the value and refuses it when the account is used or tested, with `Error reading JSON key file, please ensure file is correct. The key file must be a Google Cloud service account key.` Write the base64 encoding of the key file, for example base64encode(file(\"service-account-key.json\")), or filebase64(\"service-account-key.json\")."
	decoded, err := decodeGoogleCloudPlatformKey(text)
	switch {
	case err != nil:
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "The json_key is not base64 text",
			Detail:   detail,
		}}
	case !strings.HasPrefix(strings.TrimSpace(string(decoded)), "{"):
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "The json_key does not decode to a JSON key file",
			Detail:   detail,
		}}
	}
	return nil
}

// decodeGoogleCloudPlatformKey decodes the text the way the account test of Octopus does:
// it ignores white space and accepts both the standard and the URL-safe base64 alphabets.
func decodeGoogleCloudPlatformKey(text string) ([]byte, error) {
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n', '\v', '\f':
			return -1
		}
		return r
	}, text)
	if strings.ContainsAny(compact, "-_") {
		return base64.URLEncoding.DecodeString(compact)
	}
	return base64.StdEncoding.DecodeString(compact)
}

// warnAboutUnlimitedEnvironments reports an account that can be used in every environment.
// Octopus reads an empty list as "every environment", so an account created without
// environments is open rather than closed.
func warnAboutUnlimitedEnvironments(account accounts.IAccount) diag.Diagnostics {
	if len(account.GetEnvironmentIDs()) > 0 {
		return nil
	}
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  "The account can be used in every environment",
		Detail:   fmt.Sprintf("The account %s has no environments. An account without environments is not disabled: deployments to every environment of the space can use it. Name environments to limit the account.", account.GetID()),
	}}
}

func setGoogleCloudPlatformAccount(ctx context.Context, d *schema.ResourceData, account *accounts.GoogleCloudPlatformAccount) error {
	if err := setAttributes(d, map[string]interface{}{
		"description": account.GetDescription(),
		// Octopus drops a repeated member and answers its own spelling of an ID and of a tag
		"environments":                      keepOrderOfEqualSet(d.Get("environments"), account.GetEnvironmentIDs()),
		"name":                              account.GetName(),
		"space_id":                          account.GetSpaceID(),
		"tenant_tags":                       keepOrderOfEqualSet(d.Get("tenant_tags"), account.GetTenantTags()),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
		"tenants":                           keepOrderOfEqualSet(d.Get("tenants"), account.GetTenantIDs()),
	}); err != nil {
		return err
	}

	return nil
}