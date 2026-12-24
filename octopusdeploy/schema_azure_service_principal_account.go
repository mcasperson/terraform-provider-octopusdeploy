package octopusdeploy

import (
	"context"
	"fmt"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	uuid "github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func expandAzureServicePrincipalAccount(d *schema.ResourceData) (*accounts.AzureServicePrincipalAccount, error) {
	name := d.Get("name").(string)
	password := d.Get("password").(string)
	secretKey := core.NewSensitiveValue(password)

	applicationID, _ := uuid.Parse(d.Get("application_id").(string))
	tenantID, _ := uuid.Parse(d.Get("tenant_id").(string))
	subscriptionID, _ := uuid.Parse(d.Get("subscription_id").(string))

	account, err := accounts.NewAzureServicePrincipalAccount(name, subscriptionID, tenantID, applicationID, secretKey)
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
	return map[string]*schema.Schema{
		"application_id": {
			Description:      "The application ID of this resource. Octopus requires a GUID and refuses anything else with `Application ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.` - a GUID written without hyphens is refused the same way while mixed case is accepted - and trims the value as it maps the request.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsUUID),
		},
		"authentication_endpoint": {
			Description:      "The authentication endpoint URI for this resource. Octopus requires it whenever an Azure environment is named, refusing its absence with `Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment was selected`. It stores the value trimmed and never checks it as a URI - `not a uri` is kept as written - while this provider insists on HTTPS. When it is left out Octopus authenticates against `https://login.windows.net/`, and no `Octopus.Action.Azure.ActiveDirectoryEndPoint` variable is contributed.",
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsURLWithHTTPS),
		},
		"azure_environment": {
			Description: "The Azure environment associated with this resource. Octopus stores any value without checking it - `AzureNotReal` round-trips - but naming one makes it require both endpoints, refusing their absence with `Active Directory Endpoint Base Uri can't be empty if an isolated Azure Environment was selected` and `Resource Management Endpoint Base Uri can't be empty if an isolated Azure Environment was selected`, so all three have to be written in the same configuration; this provider rejects that combination while planning. Removing all three from the configuration clears them, so an environment that Octopus holds from outside Terraform is written away by the next apply of a configuration that names none.",
			Optional:    true,
			Type:        schema.TypeString,
			RequiredWith: []string{
				"authentication_endpoint",
				"resource_manager_endpoint",
			},
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"AzureCloud",
				"AzureChinaCloud",
				"AzureGermanCloud",
				"AzureUSGovernment",
			}, false)),
		},
		"description": {
			Description: "The description of this Azure service principal account. Octopus trims surrounding whitespace as it maps the request, so a padded description is stored trimmed and the configuration never reaches an empty plan.",
			Optional:    true,
			Type:        schema.TypeString,
		},
		"environments": {
			Computed:    true,
			Description: "A list of environment IDs associated with this resource. Every ID has to exist in the space that holds the account: an unknown one is refused with `The following resources were not found: Environments-…` and an ID belonging to another space with `Resource is not found or it doesn't exist in the current space context.` Octopus keeps the list inside the account document, so it comes back in the order it was written. Writing `[]` clears the scope, while removing the attribute from the configuration does not, because the attribute is computed and the previous value is re-sent.",
			Elem:        &schema.Schema{Type: schema.TypeString},
			Optional:    true,
			Type:        schema.TypeList,
		},
		"id": getIDSchema(),
		"name": {
			Description:      "The name of this Azure service principal account. Octopus requires it to be unique within the space, refusing a duplicate with `This account name has already been used. Please choose a different name.`, and no longer than 200 characters, refusing a longer one with `Name is too long. Maximum length is 200 characters.` It trims surrounding whitespace as it maps the request, so a padded name is stored trimmed and the configuration never reaches an empty plan.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringLenBetween(1, 200)),
		},
		"password": {
			Description:      "The password associated with this resource. It is write-only: Octopus answers only `HasValue`, so an import cannot read it and the first plan after one writes the configured password back. Octopus refuses a write that gives it no password, on create and on modify, with `Must provide a Azure Service Principal key/password.`, so the password cannot be cleared; it does not contact Azure when the account is saved, so a placeholder value is stored until a step uses it.",
			Required:         true,
			Sensitive:        true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
		},
		"resource_manager_endpoint": {
			Description:      "The resource manager endpoint URI for this resource. Octopus requires it whenever an Azure environment is named, refusing its absence with `Resource Management Endpoint Base Uri can't be empty if an isolated Azure Environment was selected`. It stores the value trimmed and never checks it as a URI, while this provider insists on HTTPS.",
			Optional:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsURLWithHTTPS),
		},
		"space_id": getSpaceIDSchema(),
		"subscription_id": {
			Description:      "The subscription ID of this resource. Octopus requires a GUID and refuses anything else with `Subscription ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, and trims the value as it maps the request.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsUUID),
		},
		"tenanted_deployment_participation": {
			Computed:    true,
			Description: "The tenanted deployment mode of the resource. Valid account types are `Untenanted`, `TenantedOrUntenanted`, or `Tenanted`. An account scoped to tenants or tenant tags cannot be `Untenanted`: Octopus rewrites the mode to `Tenanted` without reporting an error, so such a configuration never reaches an empty plan. `Tenanted` with neither tenants nor tenant tags is refused with `You must associate this item with tenants to use Tenanted deployment mode. You can associate it with certain tenants directly, or use tenant tags to associate it indirectly with any matching tenants.`",
			Optional:    true,
			Type:        schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
				"Untenanted",
				"TenantedOrUntenanted",
				"Tenanted",
			}, false)),
		},
		"tenants": {
			Computed:    true,
			Description: "A list of tenant IDs associated with this resource. Every ID has to exist in the space that holds the account: an unknown one is refused with `The following resources were not found: Tenants-…`. Octopus keeps the list inside the account document, so it comes back in the order it was written. Writing `[]` clears the scope, while removing the attribute from the configuration does not, because the attribute is computed and the previous value is re-sent.",
			Elem:        &schema.Schema{Type: schema.TypeString},
			Optional:    true,
			Type:        schema.TypeList,
		},
		"tenant_id": {
			Description:      "The tenant ID of this resource. Octopus requires a GUID and refuses anything else with `Tenant ID should be a GUID in the format 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'.`, and trims the value as it maps the request. This is the Microsoft Entra tenant that holds the application, and is not related to the `tenants` list, which names Octopus tenants.",
			Required:         true,
			Type:             schema.TypeString,
			ValidateDiagFunc: validation.ToDiagFunc(validation.IsUUID),
		},
		"tenant_tags": {
			Computed:    true,
			Description: "A list of tenant tags associated with this resource, each one a canonical tag name in the form `TagSetName/TagName`. Anything else is refused with `'…' is not a valid tag. Tags must be in the form 'TagSetName/TagName' (for example 'Region/APAC').`, and a name the space does not hold with `Unable to find matching tag from canonical tag name …`. The tag set has to include the Tenant scope. Octopus keeps the list inside the account document, so it comes back in the order it was written; writing `[]` clears it.",
			Elem:        &schema.Schema{Type: schema.TypeString},
			Optional:    true,
			Type:        schema.TypeList,
		},
	}
}

func setAzureServicePrincipalAccount(ctx context.Context, d *schema.ResourceData, account *accounts.AzureServicePrincipalAccount) error {
	if err := setAttributes(d, map[string]interface{}{
		"application_id":                    account.ApplicationID.String(),
		"authentication_endpoint":           account.AuthenticationEndpoint,
		"azure_environment":                 account.AzureEnvironment,
		"description":                       account.GetDescription(),
		"id":                                account.GetID(),
		"name":                              account.GetName(),
		"resource_manager_endpoint":         account.ResourceManagerEndpoint,
		"space_id":                          account.GetSpaceID(),
		"subscription_id":                   account.SubscriptionID.String(),
		"tenanted_deployment_participation": account.GetTenantedDeploymentMode(),
		"tenant_id":                         account.TenantID.String(),
	}); err != nil {
		return err
	}

	if err := d.Set("environments", account.GetEnvironmentIDs()); err != nil {
		return fmt.Errorf("error setting environments: %s", err)
	}

	if err := d.Set("tenants", account.GetTenantIDs()); err != nil {
		return fmt.Errorf("error setting tenants: %s", err)
	}

	if err := d.Set("tenant_tags", account.TenantTags); err != nil {
		return fmt.Errorf("error setting tenant_tags: %s", err)
	}

	return nil
}
