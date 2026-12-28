package octopusdeploy

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The guards in this file fit every SDK deployment target, because they only use the
// attributes of getDeploymentTargetSchema. So far only the Amazon ECS, Azure cloud
// service, Azure Service Fabric, Azure web app and cloud region targets use them.

var deploymentTargetLists = []string{"environments", "roles", "tenants", "tenant_tags"}

// guardDeploymentTargetSchema stops the plan from showing differences that Octopus
// removes when it stores a target, and refuses members that it drops. Do not call it
// for the schema of a data source.
func guardDeploymentTargetSchema(attributes map[string]*schema.Schema) {
	for _, name := range deploymentTargetLists {
		attributes[name].DiffSuppressFunc = suppressEqualMembers
		attributes[name].Elem.(*schema.Schema).ValidateDiagFunc = refuseBlankText
	}
	attributes["roles"].Elem.(*schema.Schema).ValidateDiagFunc = validateTargetRole

	attributes["name"].DiffSuppressFunc = suppressSurroundingWhiteSpace
	attributes["name"].ValidateDiagFunc = validateDeploymentTargetName
	attributes["space_id"].DiffSuppressFunc = suppressCaseDifference
	attributes["machine_policy_id"].DiffSuppressFunc = suppressCaseDifference

	// Not every schema of the family carries the ignored endpoint block.
	if endpoint, ok := attributes["endpoint"]; ok {
		endpoint.Deprecated = "This block is ignored. Use the attributes of the resource instead, and remove the block from the configuration."
		endpoint.DiffSuppressFunc = func(_, _, _ string, d *schema.ResourceData) bool { return d.Id() != "" }
	}

	attributes["environments"].Description = "The IDs of the environments the target belongs to. At least one is required. The order is not significant."
	attributes["is_disabled"].Description = "Whether the target is disabled, so that no deployment uses it. When this is left out, a new target is enabled and an existing one stays as it is in Octopus, so removing `is_disabled = true` does not enable the target. Set it to `false` for that."
	attributes["machine_policy_id"].Description = "The ID of the machine policy of the target. When this is left out or empty, the policy that Octopus holds stays."
	attributes["roles"].Description = "The roles (target tags) of the target. At least one is required. The order is not significant. Octopus ignores case and keeps the spelling that another target of the space already uses."
	attributes["space_id"].Description = "The ID of the space of the target. A new value replaces the target. This is refused when Octopus holds `tenants`, `tenant_tags` or `is_disabled` that the configuration does not name, because the new target would not have them."
	attributes["tenant_tags"].Description = "The canonical names of the tenant tags of the target, such as `Region/APAC`. When this is left out, the tags that Octopus holds stay. Use `[]` to remove them."
	attributes["tenanted_deployment_participation"].Description = "Whether the target takes part in deployments with a tenant (`Tenanted`), without one (`Untenanted`) or both (`TenantedOrUntenanted`). When this is left out, `TenantedOrUntenanted` stays, and otherwise the mode is `Tenanted` with `tenants` or `tenant_tags` and `Untenanted` without. `Untenanted` removes tenants and tags that the configuration does not name, and is refused together with ones that it names."
	attributes["tenants"].Description = "The IDs of the tenants of the target. When this is left out, the tenants that Octopus holds stay. Use `[]` to remove them. Without tenants and `tenant_tags`, a `Tenanted` target becomes `Untenanted`, and deployments without a tenant can use it, unless the mode is named. The order is not significant."
}

// suppressEqualMembers ignores the order, the case, surrounding white space and repeats
// of a list. Octopus keeps these lists as sets that ignore case, and answers them in an
// order and a spelling of its own.
func suppressEqualMembers(key, _, _ string, d *schema.ResourceData) bool {
	name, _, _ := strings.Cut(key, ".")
	if d.Id() == "" || !configuredValue(d.GetRawConfig(), name).IsWhollyKnown() {
		return false
	}
	current, planned := d.GetChange(name)
	return equalMembers(getSliceFromTerraformTypeList(current), getSliceFromTerraformTypeList(planned))
}

func equalMembers(left, right []string) bool {
	normalize := func(values []string) []string {
		members := make([]string, 0, len(values))
		for _, value := range values {
			members = append(members, strings.ToLower(strings.TrimSpace(value)))
		}
		slices.Sort(members)
		return slices.Compact(members)
	}
	return slices.Equal(normalize(left), normalize(right))
}

func refuseBlankText(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
		return diag.Diagnostics{{Severity: diag.Error, Summary: "The value must not be blank", AttributePath: path}}
	}
	return nil
}

func validateTargetRole(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && strings.Contains(text, "|") {
		return diag.Diagnostics{{Severity: diag.Error, Summary: "A role must not contain a pipe character (|)", AttributePath: path}}
	}
	return refuseBlankText(value, path)
}

func validateDeploymentTargetName(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && strings.EqualFold(strings.TrimSpace(text), "all") {
		return diag.Diagnostics{{Severity: diag.Error, Summary: "A deployment target must not be named \"all\"", AttributePath: path}}
	}
	return refuseBlankText(value, path)
}

// configuredValue returns null for an attribute that the configuration does not name.
func configuredValue(config cty.Value, name string) cty.Value {
	if config.IsNull() || !config.IsKnown() || !config.Type().HasAttribute(name) {
		return cty.NullVal(cty.DynamicPseudoType)
	}
	return config.GetAttr(name)
}

// hasMembers says whether a list has members. It is not known for a list that is only
// known during the apply.
func hasMembers(list cty.Value) (has bool, known bool) {
	if !list.IsKnown() {
		return false, false
	}
	return !list.IsNull() && list.LengthInt() > 0, true
}

// planTenantScope plans the tenants and the mode that Octopus is going to hold, and
// refuses the combinations that it refuses or changes without an error.
func planTenantScope(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	if err := refuseLosingLimits(d, "deployment target", "tenants", "tenant_tags", "is_disabled"); err != nil {
		return err
	}
	return planTenantedMode(d)
}

// planTenantedMode is the part of planTenantScope that fits accounts as well.
func planTenantedMode(d *schema.ResourceDiff) error {
	config := d.GetRawConfig()
	mode := configuredValue(config, "tenanted_deployment_participation")

	if !mode.IsKnown() {
		return nil
	}

	anyMembers, allKnown := false, true
	for _, name := range []string{"tenants", "tenant_tags"} {
		list := configuredValue(config, name)
		has, known := hasMembers(list)
		if list.IsNull() && d.Id() != "" {
			held := len(getSliceFromTerraformTypeList(d.Get(name))) > 0
			if held && !mode.IsNull() && mode.AsString() == string(core.TenantedDeploymentModeUntenanted) {
				// Octopus keeps a tenanted mode as long as the target has tenants, so the
				// mode can only be reached without them.
				if err := d.SetNew(name, []string{}); err != nil {
					return err
				}
				held = false
			}
			has = held
		}
		anyMembers, allKnown = anyMembers || has, allKnown && known
	}

	if !mode.IsNull() {
		return checkTenantedMode(mode.AsString(), anyMembers, allKnown)
	}

	current, _ := d.GetChange("tenanted_deployment_participation")
	planned := string(targetTenantedMode(core.TenantedDeploymentMode(current.(string)), anyMembers))
	switch {
	case d.Id() == "":
		return nil
	case !anyMembers && !allKnown && current.(string) != string(core.TenantedDeploymentModeTenantedOrUntenanted):
		// The mode follows from tenants that are only known during the apply.
		return d.SetNewComputed("tenanted_deployment_participation")
	case planned == current.(string):
		return nil
	default:
		return d.SetNew("tenanted_deployment_participation", planned)
	}
}

func checkTenantedMode(mode string, anyMembers bool, allKnown bool) error {
	switch {
	case mode == string(core.TenantedDeploymentModeUntenanted) && anyMembers:
		return fmt.Errorf("tenanted_deployment_participation is Untenanted, which Octopus changes to a tenanted mode when there are tenants or tenant tags: use Tenanted or TenantedOrUntenanted, or remove the tenants and tenant_tags")
	case mode == string(core.TenantedDeploymentModeTenanted) && !anyMembers && allKnown:
		return fmt.Errorf("tenanted_deployment_participation is Tenanted, which Octopus refuses without tenants and tenant tags: name at least one, or use another mode")
	}
	return nil
}

// checkConfiguredTenantedMode repeats the check of the plan during the apply, when all
// tenants are known.
func checkConfiguredTenantedMode(config cty.Value, target *machines.DeploymentTarget) error {
	if configuredValue(config, "tenanted_deployment_participation").IsNull() {
		return nil
	}
	return checkTenantedMode(string(target.TenantedDeploymentMode), len(target.TenantIDs)+len(target.TenantTags) > 0, true)
}

// movesToAnotherSpace says whether a new space_id replaces the entity. HasChange also
// reports a difference that a DiffSuppressFunc removes from the plan, such as in case.
func movesToAnotherSpace(d *schema.ResourceDiff) bool {
	current, planned := d.GetChange("space_id")
	return d.Id() != "" && d.HasChange("space_id") && !strings.EqualFold(current.(string), planned.(string))
}

// refuseLosingLimits refuses to replace an entity in another space when Octopus limits it
// in a way that the configuration does not name. The new one would be created without
// that limit.
func refuseLosingLimits(d *schema.ResourceDiff, kind string, limits ...string) error {
	if !movesToAnotherSpace(d) {
		return nil
	}
	config := d.GetRawConfig()
	var lost []string
	for _, name := range limits {
		if !configuredValue(config, name).IsNull() {
			continue
		}
		held, _ := d.GetChange(name)
		if disabled, _ := held.(bool); disabled || len(getSliceFromTerraformTypeList(held)) > 0 {
			lost = append(lost, name)
		}
	}
	if len(lost) > 0 {
		return fmt.Errorf("a new space_id replaces the %s %s, and the new one would lose what Octopus holds for %s: name these attributes in the configuration", kind, d.Id(), strings.Join(lost, ", "))
	}
	return nil
}

// targetTenantedMode is the mode of a target whose configuration does not name one.
func targetTenantedMode(current core.TenantedDeploymentMode, anyMembers bool) core.TenantedDeploymentMode {
	switch {
	case current == core.TenantedDeploymentModeTenantedOrUntenanted:
		return current
	case anyMembers:
		return core.TenantedDeploymentModeTenanted
	default:
		return core.TenantedDeploymentModeUntenanted
	}
}

// keepUnnamedTargetValues replaces what the configuration does not name with what
// Octopus holds now. A write replaces the whole target, and the state is as old as the
// plan: a target that was disabled or limited to tenants since would be opened again.
func keepUnnamedTargetValues(config cty.Value, target *machines.DeploymentTarget, current *machines.DeploymentTarget) {
	unnamed := func(name string) bool { return configuredValue(config, name).IsNull() }
	mode := configuredValue(config, "tenanted_deployment_participation")
	untenanted := !mode.IsNull() && mode.AsString() == string(core.TenantedDeploymentModeUntenanted)

	if unnamed("is_disabled") {
		target.IsDisabled = current.IsDisabled
	}
	if unnamed("machine_policy_id") {
		target.MachinePolicyID = current.MachinePolicyID
	}
	if unnamed("tenants") {
		target.TenantIDs = nil
		if !untenanted {
			target.TenantIDs = current.TenantIDs
		}
	}
	if unnamed("tenant_tags") {
		target.TenantTags = nil
		if !untenanted {
			target.TenantTags = current.TenantTags
		}
	}
	if mode.IsNull() {
		target.TenantedDeploymentMode = targetTenantedMode(current.TenantedDeploymentMode, len(target.TenantIDs)+len(target.TenantTags) > 0)
	}
}

// setDeploymentTargetKeepingOrder writes what all targets share. The lists stay as they are
// in the state when Octopus holds the same members, so that a refresh does not report
// another order as a change.
func setDeploymentTargetKeepingOrder(ctx context.Context, d *schema.ResourceData, target *machines.DeploymentTarget) error {
	previous := map[string]interface{}{}
	for _, name := range deploymentTargetLists {
		previous[name] = d.Get(name)
	}
	if err := setDeploymentTarget(ctx, d, target); err != nil {
		return err
	}
	return setAttributes(d, map[string]interface{}{
		"environments": keepOrderOfEqualSet(previous["environments"], target.EnvironmentIDs),
		"roles":        keepOrderOfEqualSet(previous["roles"], target.Roles),
		"tenants":      keepOrderOfEqualSet(previous["tenants"], target.TenantIDs),
		"tenant_tags":  keepOrderOfEqualSet(previous["tenant_tags"], target.TenantTags),
	})
}

// Octopus turns new roles into tags, and looks them up in a cache. A target that uses a
// role that another request is creating is refused with the ID of a tag that no
// configuration can name. The write works once the cache is up to date.
var missingRoleTag = regexp.MustCompile("Unable to find matching tag from canonical tag name or id `TagSets-[0-9]+/Tags-[0-9]+`")

func writeDeploymentTarget(ctx context.Context, target *machines.DeploymentTarget, write func(*machines.DeploymentTarget) (*machines.DeploymentTarget, error)) (*machines.DeploymentTarget, error) {
	var written *machines.DeploymentTarget
	err := errors.RetryWhile(ctx, "writing deployment target "+target.Name, func(err error) bool {
		return missingRoleTag.MatchString(err.Error())
	}, func() (err error) {
		written, err = write(target)
		return err
	})
	return written, err
}

// resolveDefaultWorkerPool returns the ID of a worker pool as Octopus writes it. Octopus
// stores any text and only fails when a step runs, so a pool it does not hold gives a warning.
func resolveDefaultWorkerPool(client *client.Client, spaceID string, workerPoolID string) (string, diag.Diagnostics) {
	if workerPoolID == "" {
		return "", nil
	}
	workerPool, err := workerpools.GetByID(client, spaceID, workerPoolID)
	if errors.IsNotFound(err) {
		return workerPoolID, diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "The worker pool does not exist",
			Detail:   fmt.Sprintf("Octopus stores the default_worker_pool_id %q, but holds no worker pool with this ID in the space of the deployment target. Steps that use the default worker pool of the target will fail.", workerPoolID),
		}}
	}
	// Someone who may edit targets may not be allowed to see worker pools.
	if err != nil || workerPool == nil || !strings.EqualFold(workerPool.GetID(), workerPoolID) {
		return workerPoolID, nil
	}
	return workerPool.GetID(), nil
}

// The limits that AWS documents for DurationSeconds of AssumeRole.
const (
	minimumAwsSessionDuration = 900
	maximumAwsSessionDuration = 43200
)

func validateAwsSessionDuration(value interface{}, path cty.Path) diag.Diagnostics {
	seconds, ok := value.(int)
	switch {
	case !ok || seconds == 0:
		return nil
	case seconds > math.MaxInt32:
		return diag.Diagnostics{{Severity: diag.Error, Summary: fmt.Sprintf("Octopus cannot store a session duration above %d seconds", math.MaxInt32), AttributePath: path}}
	case seconds < minimumAwsSessionDuration || seconds > maximumAwsSessionDuration:
		return diag.Diagnostics{{
			Severity:      diag.Warning,
			Summary:       "AWS does not accept this session duration",
			Detail:        fmt.Sprintf("Octopus stores %d seconds, but AWS only accepts %d to %d seconds, so a deployment cannot assume the role.", seconds, minimumAwsSessionDuration, maximumAwsSessionDuration),
			AttributePath: path,
		}}
	}
	return nil
}

// warnAboutSurroundingWhiteSpace is for text that Octopus passes on as it is, such as
// a value read with file(), which ends with a line break.
func warnAboutSurroundingWhiteSpace(value interface{}, path cty.Path) diag.Diagnostics {
	if text, ok := value.(string); ok && text != strings.TrimSpace(text) {
		return diag.Diagnostics{{
			Severity:      diag.Warning,
			Summary:       "The value starts or ends with white space",
			Detail:        "Octopus does not remove it and passes it on to AWS. Use trimspace() for a value that comes from a file.",
			AttributePath: path,
		}}
	}
	return nil
}
