package schemas

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const AmazonWebServicesAccountResourceDescription = "AWS account"

type AmazonWebServicesAccountSchema struct{}

type AmazonWebServicesAccountModel struct {
	AccessKey                       types.String `tfsdk:"access_key"`
	Description                     types.String `tfsdk:"description"`
	Environments                    types.List   `tfsdk:"environments"`
	Name                            types.String `tfsdk:"name"`
	Region                          types.String `tfsdk:"region"`
	SecretKey                       types.String `tfsdk:"secret_key"`
	SpaceId                         types.String `tfsdk:"space_id"`
	TenantedDeploymentParticipation types.String `tfsdk:"tenanted_deployment_participation"`
	Tenants                         types.List   `tfsdk:"tenants"`
	TenantTags                      types.List   `tfsdk:"tenant_tags"`

	ResourceModel
}

var amazonWebServicesNotBlank = regexp.MustCompile(`\S`)

func (a AmazonWebServicesAccountSchema) GetResourceSchema() resourceSchema.Schema {
	members := []validator.List{
		noNullListElementsValidator{},
		listvalidator.ValueStringsAre(stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank")),
	}

	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(AmazonWebServicesAccountResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"access_key": resourceSchema.StringAttribute{
				Description: "The access key associated with this AWS account. It must not be blank. Octopus removes surrounding white space.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank")},
			},
			"description": GetDescriptionResourceSchema(AmazonWebServicesAccountResourceDescription),
			"environments": resourceSchema.ListAttribute{
				Description: "The IDs of the environments whose deployments can use this AWS account. **An account without environments can be used in every environment of the space**, so leaving this out or setting it to `[]` opens the account instead of closing it. " +
					"The plan warns when an account loses its last environment. Every ID must name an environment in the account's space. Octopus ignores the order, the case and repeated IDs.",
				Optional:    true,
				ElementType: types.StringType,
				Validators:  members,
			},
			"name": resourceSchema.StringAttribute{
				Description: "The name of this resource. It must be unique in the space, have at most 200 characters, and not be `all`. Octopus removes surrounding white space.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
					stringvalidator.UTF8LengthAtMost(200),
					stringvalidator.NoneOfCaseInsensitive("all"),
				},
			},
			"region": resourceSchema.StringAttribute{
				Description: "The AWS region for this account, for example `us-east-2`. Octopus does not check it when the account is saved, so a misspelled region only fails when it is used. Leave this out, or use an empty string, for no region.",
				Optional:    true,
			},
			"secret_key": resourceSchema.StringAttribute{
				Description: "The secret key associated with this AWS account. It must not be blank. Octopus never returns it, so a key that was changed in Octopus is not shown in a plan, and the first plan after an import writes this value. " +
					"Octopus stores the key exactly as it is written, so a line break at the end, as `file()` returns it, makes the key useless; the plan warns about surrounding white space. Use `trimspace()` to remove it.",
				Sensitive: true,
				Required:  true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank"),
					surroundingWhiteSpaceWarning{},
				},
			},
			"space_id": resourceSchema.StringAttribute{
				Description:   "The space ID associated with this " + AmazonWebServicesAccountResourceDescription + ". Defaults to the space of the provider. Changing this replaces the account.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.RegexMatches(amazonWebServicesNotBlank, "must not be blank")},
				PlanModifiers: []planmodifier.String{spaceIDPlanModifier{}},
			},
			"tenanted_deployment_participation": resourceSchema.StringAttribute{
				Description: "The kind of deployments that can use this account. `Untenanted` allows only deployments without a tenant, and cannot be combined with `tenants` or `tenant_tags`. `Tenanted` allows only deployments for the tenants in `tenants` and `tenant_tags`, and needs at least one of them. " +
					"`TenantedOrUntenanted` allows both. When this is left out, a new account is `Tenanted` if it names tenants or tenant tags and `Untenanted` if not, and an existing `TenantedOrUntenanted` account stays that way.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.OneOf("Untenanted", "TenantedOrUntenanted", "Tenanted"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
			"tenants": resourceSchema.ListAttribute{
				Description: "The IDs of the tenants whose deployments can use this AWS account. Every ID must name a tenant in the account's space. An account without tenants and tenant tags cannot be used for any tenant. " +
					"Leaving this out keeps the tenants Octopus holds; use `[]` to remove them. Octopus ignores the order, the case and repeated IDs.",
				Optional:      true,
				Computed:      true,
				ElementType:   types.StringType,
				Validators:    members,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
			"tenant_tags": resourceSchema.ListAttribute{
				Description: "The tenant tags of this AWS account, in the form `TagSetName/TagName`. Deployments for a tenant with one of these tags can use the account. Each tag must exist in the account's space. " +
					"Leaving this out keeps the tags Octopus holds; use `[]` to remove them. Octopus ignores the order, the case and repeated tags.",
				Optional:      true,
				Computed:      true,
				ElementType:   types.StringType,
				Validators:    members,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseNonNullStateForUnknown()},
			},
		},
	}
}

// surroundingWhiteSpaceWarning reports a secret with white space around it, without
// showing the secret. Octopus stores it, and it then does not work.
type surroundingWhiteSpaceWarning struct{}

func (surroundingWhiteSpaceWarning) Description(context.Context) string {
	return "should not start or end with white space"
}

func (v surroundingWhiteSpaceWarning) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (surroundingWhiteSpaceWarning) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if value := req.ConfigValue.ValueString(); strings.TrimSpace(value) != value && strings.TrimSpace(value) != "" {
		// A warning with a path makes Terraform print the line of the configuration, with the secret.
		resp.Diagnostics.AddWarning("The secret starts or ends with white space",
			fmt.Sprintf("Octopus stores %s exactly as it is written, including the white space, so requests signed with it are refused. A line break at the end often comes from file(). Use trimspace() to remove it.", req.Path))
	}
}
