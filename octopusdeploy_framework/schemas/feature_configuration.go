package schemas

import (
	"context"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const FeatureConfigurationResourceDescription = "feature configuration"

const (
	FeatureConfigurationResourceName   = "feature_configuration"
	FeatureConfigurationDataSourceName = "feature_configuration"
)

// Octopus keeps one feature configuration per instance and addresses it by its
// route rather than by an ID it allocates, so this resource gives that document
// the same ID in every state it holds.
const FeatureConfigurationID = "features"

// The PowerShell editions Octopus runs a script with when the script names none
// of its own. Octopus reads this property into a type holding these two names,
// and answers a request naming any other with a failure of its own rather than a
// validation error, so this resource refuses one before it is sent.
const (
	FeaturePowerShellEditionDesktop = "Desktop"
	FeaturePowerShellEditionCore    = "Core"
)

type FeatureConfigurationResourceModel struct {
	BuiltInWorkerEnabled                     types.Bool   `tfsdk:"built_in_worker_enabled"`
	CommunityActionTemplatesEnabled          types.Bool   `tfsdk:"community_action_templates_enabled"`
	CompositeDockerHubRegistryFeedEnabled    types.Bool   `tfsdk:"composite_docker_hub_registry_feed_enabled"`
	ConfigureFeedsWithLocalOrSmbPathsEnabled types.Bool   `tfsdk:"configure_feeds_with_local_or_smb_paths_enabled"`
	DefaultPowerShellEdition                 types.String `tfsdk:"default_powershell_edition"`
	ExperimentalUIFeatureEnabled             types.Bool   `tfsdk:"experimental_ui_feature_enabled"`
	GitHubAppEnabled                         types.Bool   `tfsdk:"github_app_enabled"`
	HelpSidebarEnabled                       types.Bool   `tfsdk:"help_sidebar_enabled"`
	HelpSidebarSupportLink                   types.String `tfsdk:"help_sidebar_support_link"`
	HelpSidebarSupportLinkLabel              types.String `tfsdk:"help_sidebar_support_link_label"`
	KubernetesCloudTargetDiscoveryEnabled    types.Bool   `tfsdk:"kubernetes_cloud_target_discovery_enabled"`
	ProjectsPageOnboardingEnabled            types.Bool   `tfsdk:"projects_page_onboarding_enabled"`
	WebhookTriggerEnabled                    types.Bool   `tfsdk:"webhook_trigger_enabled"`

	ResourceModel
}

type FeatureConfigurationDataSourceModel struct {
	BuiltInWorkerEnabled                     types.Bool   `tfsdk:"built_in_worker_enabled"`
	CommunityActionTemplatesEnabled          types.Bool   `tfsdk:"community_action_templates_enabled"`
	CompositeDockerHubRegistryFeedEnabled    types.Bool   `tfsdk:"composite_docker_hub_registry_feed_enabled"`
	ConfigureFeedsWithLocalOrSmbPathsEnabled types.Bool   `tfsdk:"configure_feeds_with_local_or_smb_paths_enabled"`
	DefaultPowerShellEdition                 types.String `tfsdk:"default_powershell_edition"`
	ExperimentalUIFeatureEnabled             types.Bool   `tfsdk:"experimental_ui_feature_enabled"`
	GitHubAppEnabled                         types.Bool   `tfsdk:"github_app_enabled"`
	HelpSidebarEnabled                       types.Bool   `tfsdk:"help_sidebar_enabled"`
	HelpSidebarSupportLink                   types.String `tfsdk:"help_sidebar_support_link"`
	HelpSidebarSupportLinkLabel              types.String `tfsdk:"help_sidebar_support_link_label"`
	KubernetesCloudTargetDiscoveryEnabled    types.Bool   `tfsdk:"kubernetes_cloud_target_discovery_enabled"`
	ProjectsPageOnboardingEnabled            types.Bool   `tfsdk:"projects_page_onboarding_enabled"`
	WebhookTriggerEnabled                    types.Bool   `tfsdk:"webhook_trigger_enabled"`

	ID types.String `tfsdk:"id"`
}

type FeatureConfigurationSchema struct{}

var _ EntitySchemaWithResourceValidators = FeatureConfigurationSchema{}

func (s FeatureConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(FeatureConfigurationResourceDescription) + " There is one feature configuration per Octopus Deploy instance, it is system wide, so it belongs to no space, and Octopus applies it to every space at once. Octopus changes only the features a request names, so an attribute left out of this resource keeps the value the instance already holds, except for the help sidebar link, its label and the default PowerShell edition, which Octopus clears when a request leaves them out. The configuration itself cannot be removed, so destroying this resource leaves the features it wrote exactly as it wrote them.",
		Attributes: map[string]resourceSchema.Attribute{
			"built_in_worker_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus offers built-in workers, which are the workers it runs inside itself. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"community_action_templates_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus includes the community action templates - the ones published outside Octopus Deploy - among the action templates it offers. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"composite_docker_hub_registry_feed_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus pulls the images of a Docker Hub feed through a composite registry, which is how it shares the requests it makes of Docker Hub. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"configure_feeds_with_local_or_smb_paths_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus accepts feeds pointing at a local directory or an SMB share. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"default_powershell_edition": resourceSchema.StringAttribute{
				Description: "The PowerShell edition Octopus runs a script with when the script names none of its own, which is `Desktop` or `Core`. Octopus reads any other name as a broken request rather than a value it can refuse, so this attribute has to name one of these two. Leaving it out has Octopus clear the edition it holds and let the machine a step runs on decide which one it runs.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(
						FeaturePowerShellEditionDesktop,
						FeaturePowerShellEditionCore,
					),
				},
			},
			"experimental_ui_feature_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus shows the experimental screens of its web interface. Octopus reports this feature but ignores any request to change it, so this attribute is only ever what the instance reports.",
				Computed:    true,
			},
			"github_app_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus offers the Octopus Deploy GitHub App, which is how it reads the commits and pull requests of a GitHub repository. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"help_sidebar_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus shows the help sidebar of its web interface. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"help_sidebar_support_link": resourceSchema.StringAttribute{
				Description: "The link the help sidebar points at, which Octopus accepts as an `http:`, `https:`, `mailto:` or `tel:` URI and refuses as any other kind of value. Octopus trims a value before storing it and reports it trimmed, so this attribute has to name the link without any whitespace around it. Leaving it out clears the link the instance holds.",
				Optional:    true,
				Validators: []validator.String{
					featureConfigurationTrimmedValueValidator{},
				},
			},
			"help_sidebar_support_link_label": resourceSchema.StringAttribute{
				Description: "The label the help sidebar shows for its support link, which Octopus requires to be 2 to 38 characters once it has trimmed it. Octopus trims a value before storing it and reports it trimmed, so this attribute has to name the label without any whitespace around it. Leaving it out clears the label the instance holds, and naming one without a `help_sidebar_support_link` is refused, because Octopus shows a label only beside a link.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(2, 38),
					featureConfigurationTrimmedValueValidator{},
				},
			},
			"id": GetIdResourceSchema(),
			"kubernetes_cloud_target_discovery_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus lets a deployment process run a step against the Kubernetes resources of a target without naming them. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"projects_page_onboarding_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus shows the guidance it offers a space that has no projects yet. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
			"webhook_trigger_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus acts on the webhooks it is sent by a webhook trigger. Turning it off leaves every webhook trigger configured but idle. Leaving it out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
			},
		},
	}
}

func (s FeatureConfigurationSchema) GetResourceConfigValidators() []resource.ConfigValidator {
	return []resource.ConfigValidator{
		featureConfigurationSupportLinkValidator{},
	}
}

func (s FeatureConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(FeatureConfigurationResourceDescription + "s. There is one feature configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with it whether or not anything has ever been written to it"),
		Attributes: map[string]datasourceSchema.Attribute{
			"built_in_worker_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus offers built-in workers.",
				Computed:    true,
			},
			"community_action_templates_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus includes community action templates among the action templates it offers.",
				Computed:    true,
			},
			"composite_docker_hub_registry_feed_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus pulls the images of a Docker Hub feed through a composite registry.",
				Computed:    true,
			},
			"configure_feeds_with_local_or_smb_paths_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus accepts feeds pointing at a local directory or an SMB share.",
				Computed:    true,
			},
			"default_powershell_edition": datasourceSchema.StringAttribute{
				Description: "The PowerShell edition Octopus runs a script with when the script names none of its own, or null when it holds none and lets the machine a step runs on decide.",
				Computed:    true,
			},
			"experimental_ui_feature_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus shows the experimental screens of its web interface. Nothing writes this feature, so it is only ever what the instance reports.",
				Computed:    true,
			},
			"github_app_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus offers the Octopus Deploy GitHub App.",
				Computed:    true,
			},
			"help_sidebar_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus shows the help sidebar of its web interface.",
				Computed:    true,
			},
			"help_sidebar_support_link": datasourceSchema.StringAttribute{
				Description: "The link the help sidebar points at, or null when it points at none.",
				Computed:    true,
			},
			"help_sidebar_support_link_label": datasourceSchema.StringAttribute{
				Description: "The label the help sidebar shows for its support link. Octopus stores an empty label as the empty string rather than as nothing, so this is null only for a configuration that holds no label at all.",
				Computed:    true,
			},
			"id": GetIdDatasourceSchema(true),
			"kubernetes_cloud_target_discovery_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus lets a deployment process run a step against the Kubernetes resources of a target without naming them.",
				Computed:    true,
			},
			"projects_page_onboarding_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus shows the guidance it offers a space that has no projects yet.",
				Computed:    true,
			},
			"webhook_trigger_enabled": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus acts on the webhooks it is sent by a webhook trigger.",
				Computed:    true,
			},
		},
	}
}

// featureConfigurationSupportLinkValidator keeps a resource from naming the
// label of a support link without naming the link itself.
//
// Octopus validates the link of a configuration whenever its label holds
// something, so a label without a link is refused as an invalid link, which says
// nothing about the attribute that has to be added. Saying so here names the
// attribute the configuration is missing.
type featureConfigurationSupportLinkValidator struct{}

func (v featureConfigurationSupportLinkValidator) Description(_ context.Context) string {
	return "validates that a configuration naming a help sidebar support link label names a help sidebar support link as well"
}

func (v featureConfigurationSupportLinkValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v featureConfigurationSupportLinkValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var label types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("help_sidebar_support_link_label"), &label)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if label.IsNull() || label.IsUnknown() || label.ValueString() == "" {
		return
	}

	var link types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("help_sidebar_support_link"), &link)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !link.IsNull() && !link.IsUnknown() && link.ValueString() != "" {
		return
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("help_sidebar_support_link"),
		"help sidebar support link is missing",
		"The configuration names a help sidebar support link label without naming a help sidebar support link; Octopus shows a label beside a link, so a configuration has to name the link as well.",
	)
}

// featureConfigurationTrimmedValueValidator refuses a value with whitespace
// around it.
//
// Octopus trims such a value before storing it and reports it trimmed, while
// Terraform refuses a provider that plans anything other than what the
// configuration names, so a padded value can neither be written nor kept quiet:
// every plan after it would name the same change again. Saying so here names the
// value that has to lose its padding.
type featureConfigurationTrimmedValueValidator struct{}

func (v featureConfigurationTrimmedValueValidator) Description(_ context.Context) string {
	return "validates that a value names no whitespace around it, which Octopus trims before storing the value"
}

func (v featureConfigurationTrimmedValueValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v featureConfigurationTrimmedValueValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	if value == strings.TrimSpace(value) {
		return
	}

	resp.Diagnostics.AddAttributeError(
		req.Path,
		"value has whitespace around it",
		"The configuration names this value with whitespace around it; Octopus trims that whitespace before storing the value and reports it trimmed, so the configuration has to name the value without it.",
	)
}
