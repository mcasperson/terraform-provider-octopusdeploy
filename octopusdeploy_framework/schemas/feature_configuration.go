package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf16"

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
		Description: util.GetResourceSchemaDescription(FeatureConfigurationResourceDescription) + " There is one feature configuration per Octopus Deploy instance, it is system wide, so it belongs to no space, and Octopus applies it to every space at once. Octopus changes only the features a request names, so an attribute left out of this resource keeps the value the instance already holds, except for the help sidebar link, its label and the default PowerShell edition, which Octopus clears when a request leaves them out. The configuration itself cannot be removed, so destroying this resource leaves the features it wrote exactly as it wrote them. Reading it needs no permission; writing it needs the `ConfigureServer` permission, and turning the built-in worker or feeds with local or SMB paths on while they are off additionally needs `AdministerSystem`.",
		Attributes: map[string]resourceSchema.Attribute{
			"built_in_worker_enabled": resourceSchema.BoolAttribute{
				Description: "Whether Octopus offers built-in workers, which are the workers it runs inside itself. Leaving it out keeps the value the instance already holds. Turning this feature on while it is off needs the `AdministerSystem` permission as well as the `ConfigureServer` permission every write needs, which Octopus refuses for anyone without it.",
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
				Description: "Whether Octopus accepts feeds pointing at a local directory or an SMB share. Leaving it out keeps the value the instance already holds. Turning this feature on while it is off needs the `AdministerSystem` permission as well as the `ConfigureServer` permission every write needs, which Octopus refuses for anyone without it.",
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
				Description: "The link the help sidebar points at. Octopus accepts an `http:`, `https:`, `mailto:` or `tel:` URI and refuses any other kind of value, comparing the scheme case sensitively, so an upper-case scheme such as `HTTPS:` is refused as well. An `http:` or `https:` link also has to name a host, and it must not carry a user name or password, because the portal shows the link to every user of the instance and would hand such a credential to all of them; this attribute refuses both before it sends them. Octopus trims a value before storing it and reports it trimmed, so this attribute has to name the link without any whitespace around it. Leaving it out clears the link the instance holds; naming an empty string is refused, because a link the sidebar cannot point at manages nothing.",
				Optional:    true,
				Validators: []validator.String{
					featureConfigurationLinkValidator{},
					featureConfigurationTrimmedValueValidator{},
				},
			},
			"help_sidebar_support_link_label": resourceSchema.StringAttribute{
				Description: "The label the help sidebar shows for its support link, which Octopus requires to be 2 to 38 characters counted in UTF-16 code units - an emoji counts as two - and refuses as anything shorter or longer, so this attribute is measured the same way rather than by bytes or runes. Octopus trims a value before storing it and reports it trimmed, so this attribute has to name the label without any whitespace around it. Leaving it out clears the label the instance holds, and naming one without a `help_sidebar_support_link` is refused, because Octopus shows a label only beside a link.",
				Optional:    true,
				Validators: []validator.String{
					featureConfigurationLabelValidator{},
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

// featureConfigurationLinkValidator refuses a support link Octopus does not
// accept as one, or accepts but should never be written.
//
// Octopus accepts a link only when it is an absolute URI beginning - compared
// case sensitively - with http:, https:, mailto: or tel:, and the portal shows
// the link to every user of the instance, so a link carrying a user name or
// password would hand that credential to all of them. An upper-case scheme, a
// link with no host and a value that is not a URI at all are all refused by
// Octopus at apply time, which this refuses while planning instead.
type featureConfigurationLinkValidator struct{}

var _ validator.String = featureConfigurationLinkValidator{}

func (featureConfigurationLinkValidator) Description(context.Context) string {
	return "must be an http:, https:, mailto: or tel: URI, compared case sensitively; an http: or https: URI must name a host and carry no user name or password"
}

func (v featureConfigurationLinkValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (featureConfigurationLinkValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	// A value with white space around it belongs to the trim validator, which
	// names the padding; refusing it here as well would report one problem
	// twice.
	if value != strings.TrimSpace(value) {
		return
	}

	problem := ""
	switch {
	case value == "":
		problem = "it is empty; leave the attribute out to clear the link the instance holds"
	case featureConfigurationHasControlCharacter(value):
		problem = "it carries a control character, which no browser opens and no phone dials"
	case strings.HasPrefix(value, "mailto:"), strings.HasPrefix(value, "tel:"):
		// A mailto address and a tel number carry no host, and a tel number
		// may hold white space as its formatting, so nothing else is checked.
	case strings.HasPrefix(value, "http:"), strings.HasPrefix(value, "https:"):
		problem = featureConfigurationWebLinkProblem(value)
	default:
		problem = "it does not begin with http:, https:, mailto: or tel:, which Octopus compares case sensitively, so an upper-case scheme is refused as well"
	}
	if problem == "" {
		return
	}

	resp.Diagnostics.AddAttributeError(req.Path, "Invalid help sidebar support link",
		fmt.Sprintf("Attribute %s %s: %s.", req.Path, featureConfigurationLinkValidator{}.Description(ctx), problem))
}

// featureConfigurationWebLinkProblem names what is wrong with an http: or
// https: link, answering "" when Octopus would accept it.
func featureConfigurationWebLinkProblem(value string) string {
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Sprintf("it is not a valid absolute URI (%s)", err)
	}

	if parsed.Hostname() == "" {
		return "it names no host"
	}

	if parsed.User != nil {
		return "it carries a user name or password; the portal shows the link to every user of the instance, so Octopus would hand the credential to all of them"
	}

	return ""
}

// featureConfigurationHasControlCharacter reports whether a value carries an
// ASCII control character, which Octopus refuses in a link at every scheme.
func featureConfigurationHasControlCharacter(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7F {
			return true
		}
	}

	return false
}

// featureConfigurationLabelValidator refuses a support link label Octopus does
// not store.
//
// Octopus measures the label in UTF-16 code units - an emoji counts as two -
// between two and thirty eight characters. A byte or a rune count disagrees
// with it at both ends: a one character label of two bytes passes a byte count
// of two but is one character to Octopus, and a label of nineteen emoji is well
// within thirty eight characters but far beyond a byte count of thirty eight.
type featureConfigurationLabelValidator struct{}

var _ validator.String = featureConfigurationLabelValidator{}

func (featureConfigurationLabelValidator) Description(context.Context) string {
	return "must be 2 to 38 characters long, counted in UTF-16 code units the way Octopus counts them"
}

func (v featureConfigurationLabelValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (featureConfigurationLabelValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	length := len(utf16.Encode([]rune(req.ConfigValue.ValueString())))
	if length >= 2 && length <= 38 {
		return
	}

	resp.Diagnostics.AddAttributeError(req.Path, "Invalid help sidebar support link label",
		fmt.Sprintf("Attribute %s: the string length must be between 2 and 38 characters, counted in UTF-16 code units the way Octopus counts them; this label is %d character(s) long.", req.Path, length))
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
