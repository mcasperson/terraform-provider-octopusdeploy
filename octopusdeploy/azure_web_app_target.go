package octopusdeploy

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

var (
	octopusExpression = regexp.MustCompile(`#\{[^}]*\}`)
	accountIDPattern  = regexp.MustCompile(`(?i)^accounts-([0-9]+)$`)
)

// webAppNameHoldsSlot says whether a step reads a slot from the name of the web app. It
// splits "site/slot" and "site(slot)", and then ignores the slot of the target, also when
// nothing follows the separator: "site/" always deploys to the web app itself.
func webAppNameHoldsSlot(webAppName string) bool {
	return strings.ContainsAny(octopusExpression.ReplaceAllString(webAppName, ""), "/(")
}

func checkWebAppSlot(webAppName string, slotName string) error {
	if slotName != "" && webAppNameHoldsSlot(webAppName) {
		return fmt.Errorf("web_app_name %q holds a separator for a deployment slot (\"/\" or \"(\"), so a step ignores web_app_slot_name %q and can deploy to production: name only the web app in web_app_name", webAppName, slotName)
	}
	return nil
}

// planAzureWebAppDeploymentTarget refuses a slot that a step would ignore, and shows a
// default worker pool that is removed with "".
func planAzureWebAppDeploymentTarget(ctx context.Context, d *schema.ResourceDiff, m interface{}) error {
	config := d.GetRawConfig()

	webAppName, _, nameKnown := configuredText(config, "web_app_name")
	slotName, _, slotKnown := configuredText(config, "web_app_slot_name")
	if nameKnown && slotKnown {
		if err := checkWebAppSlot(webAppName, slotName); err != nil {
			return err
		}
	}

	workerPoolID, named, known := configuredText(config, "default_worker_pool_id")
	if held, _ := d.GetChange("default_worker_pool_id"); d.Id() != "" && named && known && workerPoolID == "" && held.(string) != "" {
		if err := d.SetNew("default_worker_pool_id", ""); err != nil {
			return err
		}
	}
	return planTenantScope(ctx, d, m)
}

// keepUnnamedWebAppValues replaces what the configuration does not name with what Octopus
// holds now.
func keepUnnamedWebAppValues(d *schema.ResourceData, target *machines.DeploymentTarget, current *machines.DeploymentTarget) {
	config := d.GetRawConfig()
	keepUnnamedTargetValues(config, target, current)

	endpoint, held := target.Endpoint.(*machines.AzureWebAppEndpoint), current.Endpoint.(*machines.AzureWebAppEndpoint)
	if text, named, _ := configuredText(config, "default_worker_pool_id"); !named {
		endpoint.DefaultWorkerPoolID = held.DefaultWorkerPoolID
	} else {
		// The SDK answers the value of the state for an empty text.
		endpoint.DefaultWorkerPoolID = text
	}

	// Without a slot the target deploys to production. The plan shows that it removes one,
	// unless the slot was set after the plan. The next plan shows it then.
	_, slotNamed, _ := configuredText(config, "web_app_slot_name")
	if known, _ := d.GetChange("web_app_slot_name"); !slotNamed && known.(string) == "" && !webAppNameHoldsSlot(endpoint.WebAppName) {
		endpoint.WebAppSlotName = held.WebAppSlotName
	}
}

// checkAzureWebAppDeploymentTarget repeats the checks of the plan with the values that are
// only known now, corrects the IDs, and returns what Octopus stores but cannot use.
func checkAzureWebAppDeploymentTarget(client *client.Client, d *schema.ResourceData, target *machines.DeploymentTarget) (diag.Diagnostics, error) {
	config, endpoint := d.GetRawConfig(), target.Endpoint.(*machines.AzureWebAppEndpoint)
	if err := checkConfiguredTenantedMode(config, target); err != nil {
		return nil, err
	}
	if err := checkWebAppSlot(endpoint.WebAppName, endpoint.WebAppSlotName); err != nil {
		return nil, err
	}

	accountID, err := resolveTargetAccount(client, target.SpaceID, endpoint.AccountID)
	if err != nil {
		return nil, err
	}
	endpoint.AccountID = accountID

	workerPoolID, warnings := resolveDefaultWorkerPool(client, target.SpaceID, endpoint.DefaultWorkerPoolID)
	endpoint.DefaultWorkerPoolID = workerPoolID
	return warnings, nil
}

// resolveTargetAccount returns the ID of an account as Octopus writes it. Octopus stores
// the ID of a target in any case, but then refuses every deployment and health check,
// because it does not find the account.
func resolveTargetAccount(client *client.Client, spaceID string, accountID string) (string, error) {
	accountID = canonicalAccountID(accountID)
	account, err := accounts.GetByID(client, spaceID, accountID)
	if errors.IsNotFound(err) {
		return "", fmt.Errorf("account_id is %q, but Octopus holds no account with this ID in the space of the deployment target. The name of an account does not work", accountID)
	}
	// Octopus reports a missing permission itself when it stores the target.
	if err != nil || account == nil || !strings.EqualFold(account.GetID(), accountID) {
		return accountID, nil
	}
	return account.GetID(), nil
}

func canonicalAccountID(accountID string) string {
	return accountIDPattern.ReplaceAllString(strings.TrimSpace(accountID), "Accounts-$1")
}

// usableAccountID returns nothing for an ID in another case, which Octopus holds but
// cannot find, so that the next plan writes it again.
func usableAccountID(accountID string) string {
	if accountID != canonicalAccountID(accountID) {
		return ""
	}
	return accountID
}

// warnAboutRemovedSlot reports an update after which deployments go to production.
func warnAboutRemovedSlot(target *machines.DeploymentTarget, current *machines.DeploymentTarget) diag.Diagnostics {
	endpoint, held := target.Endpoint.(*machines.AzureWebAppEndpoint), current.Endpoint.(*machines.AzureWebAppEndpoint)
	if held.WebAppSlotName == "" || endpoint.WebAppSlotName != "" || webAppNameHoldsSlot(endpoint.WebAppName) {
		return nil
	}
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  "The deployment target no longer has a deployment slot",
		Detail:   fmt.Sprintf("The target %s used the slot %q. Deployments to it now go to the web app %q itself, which is its production slot.", current.GetID(), held.WebAppSlotName, endpoint.WebAppName),
	}}
}

// validateSlotName accepts "" as "no slot". Octopus trims a blank text to that as well,
// and the target then deploys to production.
func validateSlotName(value interface{}, path cty.Path) diag.Diagnostics {
	text, ok := value.(string)
	switch {
	case !ok || text == "":
		return nil
	case strings.EqualFold(strings.TrimSpace(text), "production"):
		return diag.Diagnostics{{
			Severity:      diag.Warning,
			Summary:       "The production slot has no name",
			Detail:        fmt.Sprintf("Octopus looks for a deployment slot with the name %q next to the web app. Leave web_app_slot_name out to deploy to the web app itself.", text),
			AttributePath: path,
		}}
	}
	return validateAll(refuseBlankText, refuseDateText, warnAboutAzureName(""))(value, path)
}

// warnAboutAzureName finds characters that no name in Azure can have, such as an invisible
// one or a path. Octopus builds the address of the web app from these names.
func warnAboutAzureName(alsoAllowed string) schema.SchemaValidateDiagFunc {
	return func(value interface{}, path cty.Path) diag.Diagnostics {
		text, ok := value.(string)
		if !ok {
			return nil
		}
		literal := octopusExpression.ReplaceAllString(strings.TrimSpace(text), "")
		invalid := strings.IndexFunc(literal, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && !strings.ContainsRune(alsoAllowed, r)
		})
		if invalid < 0 {
			return nil
		}
		return diag.Diagnostics{{
			Severity:      diag.Warning,
			Summary:       "The value is not a name that Azure accepts",
			Detail:        fmt.Sprintf("Octopus stores %+q without checking it, but Azure does not allow the character %+q in this name. Health checks of the target or deployments to it will probably fail.", text, []rune(literal[invalid:])[0]),
			AttributePath: path,
		}}
	}
}
