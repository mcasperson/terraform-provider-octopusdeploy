package octopusdeploy_framework

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithValidateConfig = &projectResource{}

// ValidateConfig refuses a configuration that gives one setting two values, or that has no lifecycle.
func (r *projectResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(validateProjectTemplate(config)...)

	// Expand takes only the first of each of these blocks, so a second one would
	// be silently dropped from the request while the configuration still named it.
	for _, check := range []struct {
		name  string
		value types.List
	}{
		{"connectivity_policy", config.ConnectivityPolicy},
		{"versioning_strategy", config.VersioningStrategy},
		{"release_creation_strategy", config.ReleaseCreationStrategy},
		{"git_anonymous_persistence_settings", config.GitAnonymousPersistenceSettings},
		{"git_github_app_persistence_settings", config.GitGitHubAppPersistenceSettings},
		{"git_library_persistence_settings", config.GitLibraryPersistenceSettings},
		{"git_username_password_persistence_settings", config.GitUsernamePasswordPersistenceSettings},
		{"jira_service_management_extension_settings", config.JiraServiceManagementExtensionSettings},
		{"servicenow_extension_settings", config.ServiceNowExtensionSettings},
	} {
		if len(check.value.Elements()) > 1 {
			resp.Diagnostics.AddAttributeError(path.Root(check.name), "Duplicate block",
				"Only one "+check.name+" block is allowed; a second one would be silently ignored.")
		}
	}
	gitBlocks := 0
	for _, value := range []types.List{
		config.GitAnonymousPersistenceSettings, config.GitGitHubAppPersistenceSettings,
		config.GitLibraryPersistenceSettings, config.GitUsernamePasswordPersistenceSettings,
	} {
		if len(value.Elements()) > 0 {
			gitBlocks++
		}
	}
	if gitBlocks > 1 {
		resp.Diagnostics.AddAttributeError(path.Root("git_anonymous_persistence_settings"), "Conflicting persistence settings",
			"Only one git persistence settings block may be set; the others would be silently ignored.")
	}

	// Template parameters are matched by name on read, so duplicates are lost.
	if !config.Template.IsNull() && !config.Template.IsUnknown() {
		var templates []templateModel
		if d := config.Template.ElementsAs(ctx, &templates, false); d.HasError() {
			resp.Diagnostics.Append(d...)
		} else {
			seen := map[string]bool{}
			for _, template := range templates {
				if seen[strings.ToLower(template.Name.ValueString())] {
					resp.Diagnostics.AddAttributeError(path.Root("template"), "Duplicate template name",
						"Template parameter names must be unique within a project; a duplicate would be lost on read.")
					break
				}
				seen[strings.ToLower(template.Name.ValueString())] = true
			}
		}
	}

	deprecated := config.AllowDeploymentsToNoTargets
	if deprecated.IsNull() || deprecated.IsUnknown() || config.ConnectivityPolicy.IsUnknown() || len(config.ConnectivityPolicy.Elements()) == 0 {
		return
	}

	var policies []connectivityPolicyModel
	resp.Diagnostics.Append(config.ConnectivityPolicy.ElementsAs(ctx, &policies, true)...)
	if resp.Diagnostics.HasError() || policies[0].AllowDeploymentsToNoTargets.IsUnknown() {
		return
	}
	if policies[0].AllowDeploymentsToNoTargets.ValueBool() != deprecated.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("allow_deployments_to_no_targets"),
			"Conflicting values for allow_deployments_to_no_targets",
			"The deprecated attribute and the connectivity_policy block set this to different values. Remove the attribute and keep the one in connectivity_policy.",
		)
	}
}

// plannedConnectivityPolicy is the connectivity_policy block, or, without one, the policy
// Octopus holds with the deprecated allow_deployments_to_no_targets applied to it. It is
// nil when the configuration names neither.
func plannedConnectivityPolicy(ctx context.Context, model projectResourceModel, held *core.ConnectivityPolicy) *core.ConnectivityPolicy {
	if policy := expandConnectivityPolicy(ctx, model.ConnectivityPolicy); policy != nil {
		return policy
	}
	if model.AllowDeploymentsToNoTargets.IsNull() || model.AllowDeploymentsToNoTargets.IsUnknown() {
		return nil
	}

	policy := core.ConnectivityPolicy{SkipMachineBehavior: core.SkipMachineBehaviorNone}
	if held != nil {
		policy = *held
	}
	policy.AllowDeploymentsToNoTargets = model.AllowDeploymentsToNoTargets.ValueBool()
	return &policy
}

// planDiscreteChannelRelease gives is_discrete_channel_release and its deprecated name the
// same planned value. They are one setting in Octopus, so the one the configuration leaves
// out changes along with the other.
func planDiscreteChannelRelease(config projectResourceModel, plan *projectResourceModel) {
	if !config.IsDiscreteChannelRelease.IsNull() {
		plan.DiscreteChannelRelease = plan.IsDiscreteChannelRelease
	} else if !config.DiscreteChannelRelease.IsNull() {
		plan.IsDiscreteChannelRelease = plan.DiscreteChannelRelease
	}
}

func plannedDiscreteChannelRelease(model projectResourceModel) bool {
	if model.IsDiscreteChannelRelease.IsNull() || model.IsDiscreteChannelRelease.IsUnknown() {
		return model.DiscreteChannelRelease.ValueBool()
	}
	return model.IsDiscreteChannelRelease.ValueBool()
}
