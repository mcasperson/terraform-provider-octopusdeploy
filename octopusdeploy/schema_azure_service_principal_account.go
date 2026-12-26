package octopusdeploy

import (
	"fmt"
	"maps"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	uuid "github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandAzureServicePrincipalAccount(d *schema.ResourceData) (*accounts.AzureServicePrincipalAccount, error) {
	name := d.Get("name").(string)
	password := d.Get("password").(string)

	applicationID, err := uuid.Parse(d.Get("application_id").(string))
	if err != nil {
		return nil, fmt.Errorf("application_id: %w", err)
	}
	tenantID, err := uuid.Parse(d.Get("tenant_id").(string))
	if err != nil {
		return nil, fmt.Errorf("tenant_id: %w", err)
	}
	subscriptionID, err := uuid.Parse(d.Get("subscription_id").(string))
	if err != nil {
		return nil, fmt.Errorf("subscription_id: %w", err)
	}

	account, err := accounts.NewAzureServicePrincipalAccount(name, subscriptionID, tenantID, applicationID, core.NewSensitiveValue(password))
	if err != nil {
		// the client constructor answers a nil account for a name or password it
		// refuses, so the error must be returned before the account is touched
		return nil, err
	}
	account.ID = d.Id()

	if v, ok := d.GetOk("authentication_endpoint"); ok {
		account.AuthenticationEndpoint = v.(string)
	}

	// Octopus reads the isolated cloud from this field alone - it contributes
	// Octopus.Action.Azure.Environment only when the account names one - so a
	// configured value that never travels lands as null in state and leaves every
	// plan asking for it.
	if v, ok := d.GetOk("azure_environment"); ok {
		account.AzureEnvironment = v.(string)
	}

	if v, ok := d.GetOk("description"); ok {
		account.SetDescription(v.(string))
	}

	if v, ok := d.GetOk("environments"); ok {
		account.EnvironmentIDs = getSliceFromTerraformTypeList(v)
	}

	if v, ok := d.GetOk("name"); ok {
		account.SetName(v.(string))
	}

	if v, ok := d.GetOk("resource_manager_endpoint"); ok {
		account.ResourceManagerEndpoint = v.(string)
	}

	if v, ok := d.GetOk("space_id"); ok {
		account.SetSpaceID(v.(string))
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

func getAzureServicePrincipalAccountSchema() map[string]*schema.Schema {
	attributes := getScopedAccountSchema("Azure service principal")
	maps.Copy(attributes, getAzureSignInSchema("Octopus sends the password to this server, and uses the public Azure cloud when this is left out. End it with a slash: without one, the account test and the lists of Azure resources in Octopus fail, so the plan warns about it."))
	attributes["authentication_endpoint"].ValidateDiagFunc = validateSignInEndpoint
	attributes["password"] = &schema.Schema{
		Description:      "The client secret of the app registration. Octopus never returns it, so an import does not read it, and a password that is changed in Octopus does not show in the plan. Every update writes the password that Terraform knows. After an import with `ignore_changes` for the password, an update keeps the one in Octopus, except when `authentication_endpoint` changes to a server that is not one of Microsoft's: this is refused, because that server would receive the password. It can't be blank or a date and time, such as `2024-01-01T00:00:00Z`, which Octopus stores in another form. The apply warns about white space at the start or the end. Octopus does not check the password when it saves the account.",
		Required:         true,
		Sensitive:        true,
		Type:             schema.TypeString,
		ValidateDiagFunc: refuseBlankText,
	}
	return attributes
}

// validateSignInEndpoint also warns about a missing slash. The server adds the tenant ID directly to
// the text: https://login.example.com becomes the host login.example.com33333333-....
// Steps add a slash themselves, so that they work and the account test does not.
func validateSignInEndpoint(value interface{}, path cty.Path) diag.Diagnostics {
	if diags := validateAzureEndpoint(value, path); diags.HasError() {
		return diags
	}
	text, ok := value.(string)
	if !ok || strings.HasSuffix(text, "/") {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Warning,
		Summary:       "The endpoint does not end with a slash",
		Detail:        fmt.Sprintf("Octopus adds the tenant ID directly to %q, so the account test and the lists of Azure resources in Octopus fail. Use %q.", text, text+"/"),
		AttributePath: path,
	}}
}

// checkAzureServicePrincipalPassword refuses a password that Octopus stores in another form.
// It does not name the attribute in the diagnostic, because Terraform would print the line
// of the configuration with the password.
func checkAzureServicePrincipalPassword(password string) error {
	if octopusDate.MatchString(password) {
		return fmt.Errorf("the password looks like a date and time, and Octopus stores such a text in another form: use another password")
	}
	return nil
}

func planAzureServicePrincipalAccount(d *schema.ResourceDiff) error {
	if password := configuredValue(d.GetRawConfig(), "password"); password.IsKnown() && !password.IsNull() {
		if err := checkAzureServicePrincipalPassword(password.AsString()); err != nil {
			return err
		}
	}
	return planAccountScope(d)
}

// checkAzureServicePrincipalAccount repeats the checks of the plan with the values that are
// only known during the apply.
func checkAzureServicePrincipalAccount(d *schema.ResourceData, account *accounts.AzureServicePrincipalAccount) error {
	if err := checkAzureServicePrincipalPassword(d.Get("password").(string)); err != nil {
		return err
	}
	return checkAccountTenantedMode(d.GetRawConfig(), account)
}

// keepUnknownAzurePassword keeps a password that neither the configuration nor the state
// knows, such as after an import with ignore_changes. It must not follow the account to a
// server that is not one of Microsoft's, because Octopus sends it there.
func keepUnknownAzurePassword(account *accounts.AzureServicePrincipalAccount, current *accounts.AzureServicePrincipalAccount) error {
	if account.ApplicationPassword.HasValue {
		return nil
	}
	planned := account.AuthenticationEndpoint
	_, isMicrosoft := azureCloudOfHost[azureHost(planned)]
	if planned != "" && !isMicrosoft && !strings.EqualFold(strings.TrimSuffix(planned, "/"), strings.TrimSuffix(current.AuthenticationEndpoint, "/")) {
		return fmt.Errorf("authentication_endpoint changes to %s, and Octopus holds a password for the account that Terraform does not know: set password, so that the stored one is not sent to another server", planned)
	}
	account.ApplicationPassword = &core.SensitiveValue{HasValue: true}
	return nil
}

// warnAboutAzureServicePrincipalAccount reports what Octopus stores and cannot use, as far as
// SDK v2 cannot do that while planning.
func warnAboutAzureServicePrincipalAccount(d *schema.ResourceData, account *accounts.AzureServicePrincipalAccount) diag.Diagnostics {
	diags := warnAboutOtherAzureCloud(account.AzureEnvironment, account.AuthenticationEndpoint, account.ResourceManagerEndpoint)
	if password := d.Get("password").(string); password != strings.TrimSpace(password) {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "The password starts or ends with white space",
			Detail:   "Octopus does not remove it and sends it to Azure. Use trimspace() for a value that comes from a file.",
		})
	}
	return diags
}

func setAzureServicePrincipalAccount(d *schema.ResourceData, account *accounts.AzureServicePrincipalAccount) error {
	return setAttributes(d, map[string]interface{}{
		"application_id":          account.ApplicationID.String(),
		"authentication_endpoint": account.AuthenticationEndpoint,
		"azure_environment":       account.AzureEnvironment,
		"description":             account.GetDescription(),
		// Octopus drops a repeated member and answers its own spelling of an ID
		"environments":                      keepOrderOfEqualSet(d.Get("environments"), account.GetEnvironmentIDs()),
		"id":                                account.GetID(),
		"name":                              account.GetName(),
		"resource_manager_endpoint":         account.ResourceManagerEndpoint,
		"space_id":                          account.GetSpaceID(),
		"subscription_id":                   account.SubscriptionID.String(),
		"tenant_id":                         account.TenantID.String(),
		"tenant_tags":                       keepOrderOfEqualSet(d.Get("tenant_tags"), account.GetTenantTags()),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
		"tenants":                           keepOrderOfEqualSet(d.Get("tenants"), account.GetTenantIDs()),
	})
}
