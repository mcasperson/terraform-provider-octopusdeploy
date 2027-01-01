package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const SigningKeyConfigurationResourceDescription = "signing key configuration"

const (
	SigningKeyConfigurationResourceName   = "signing_key_configuration"
	SigningKeyConfigurationDataSourceName = "signing_key_configuration"
)

// Octopus keeps one signing key configuration per instance and addresses it by
// its route rather than by an ID it allocates - the document it stores is
// reported as the fixed ID it names rather than one of its own - so this
// resource gives that document the same ID in every state it holds.
const SigningKeyConfigurationID = "signing-key"

// The span Octopus accepts for the two day counts of the configuration, which it
// enforces itself and refuses anything outside of.
const (
	SigningKeyConfigurationMinimumDays = 1
	SigningKeyConfigurationMaximumDays = 365
)

// SigningKeyConfigurationHostingLocations are the hosting locations Octopus
// accepts. It matches them without regard to case but answers them in the
// canonical spelling written here, so only that spelling can be planned:
// a non-canonical spelling would never match the state Octopus answers.
var SigningKeyConfigurationHostingLocations = []string{"Internal", "External"}

type SigningKeyConfigurationResourceModel struct {
	ExpireAfterDays          types.Int64  `tfsdk:"expire_after_days"`
	PublicKeyHostingLocation types.String `tfsdk:"public_key_hosting_location"`
	RevokeAfterDays          types.Int64  `tfsdk:"revoke_after_days"`

	ResourceModel
}

type SigningKeyConfigurationDataSourceModel struct {
	ExpireAfterDays          types.Int64  `tfsdk:"expire_after_days"`
	ID                       types.String `tfsdk:"id"`
	PublicKeyHostingLocation types.String `tfsdk:"public_key_hosting_location"`
	RevokeAfterDays          types.Int64  `tfsdk:"revoke_after_days"`
}

type SigningKeyConfigurationSchema struct{}

var _ EntitySchema = SigningKeyConfigurationSchema{}

func (s SigningKeyConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(SigningKeyConfigurationResourceDescription) + " There is one signing key configuration per Octopus Deploy instance and it is system wide, so it belongs to no space, and it governs the keys Octopus signs the tokens it mints for others to verify with - the outbound OpenID Connect tokens, GitHub App installation tokens and Octopus ID registration token whose public halves it publishes at `/.well-known/jwks`. Destroying this resource changes nothing: Octopus offers no way of removing the configuration, so the instance keeps what was written here until something else writes it.",
		Attributes: map[string]resourceSchema.Attribute{
			"expire_after_days": resourceSchema.Int64Attribute{
				Description: "How many days an Octopus signing key is valid for before Octopus rotates it, which it will only accept between 1 and 365. Octopus requires a value for this with every request it accepts, so the provider always writes one: leaving this attribute out keeps the value the instance already holds, which is what a configuration naming only the other attributes, or one imported onto an instance holding a value of its own, is left with.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.Int64{
					int64validator.Between(SigningKeyConfigurationMinimumDays, SigningKeyConfigurationMaximumDays),
				},
			},
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the configuration of the instance. Octopus addresses that configuration by its route and reports no ID of its own for it, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"public_key_hosting_location": resourceSchema.StringAttribute{
				Description: "Whether Octopus hosts the public halves of its signing keys itself as `Internal`, which publishes them at `/.well-known/jwks` for anything that verifies its tokens to read, or leaves them to be hosted elsewhere as `External`, which takes the outbound keys out of the rotation Octopus performs because the customer rotates those themselves. Octopus answers the location in the canonical spelling `Internal`/`External` regardless of the case written, so only those spellings are accepted. Octopus reads a location it is not given as `Internal`, so the provider always writes one: leaving this attribute out keeps the location the instance already holds rather than settling on `Internal`, which is what a configuration naming only the day counts, or one imported onto an instance hosting its keys externally, is left with.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf(SigningKeyConfigurationHostingLocations...),
				},
			},
			"revoke_after_days": resourceSchema.Int64Attribute{
				Description: "How many days after a signing key expires Octopus revokes it, which is how long a rotated key keeps verifying the tokens it signed for, and which it will only accept between 1 and 365. Octopus requires a value for this with every request it accepts, so the provider always writes one: leaving this attribute out keeps the value the instance already holds.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.Int64{
					int64validator.Between(SigningKeyConfigurationMinimumDays, SigningKeyConfigurationMaximumDays),
				},
			},
		},
	}
}

func (s SigningKeyConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(SigningKeyConfigurationResourceDescription + ". There is one signing key configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with it whether or not it has ever rotated a signing key"),
		Attributes: map[string]datasourceSchema.Attribute{
			"expire_after_days": datasourceSchema.Int64Attribute{
				Description: "How many days an Octopus signing key is valid for before Octopus rotates it.",
				Computed:    true,
			},
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its signing key configuration, which Octopus reports as the fixed ID of its singleton, so it is the same for every instance.",
				Computed:    true,
			},
			"public_key_hosting_location": datasourceSchema.StringAttribute{
				Description: "Whether Octopus hosts the public halves of its signing keys itself as `Internal`, or leaves them to be hosted elsewhere as `External`.",
				Computed:    true,
			},
			"revoke_after_days": datasourceSchema.Int64Attribute{
				Description: "How many days after a signing key expires Octopus revokes it.",
				Computed:    true,
			},
		},
	}
}
