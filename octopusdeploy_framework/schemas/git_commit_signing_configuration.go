package schemas

import (
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const GitCommitSigningConfigurationResourceDescription = "git commit signing configuration"

const (
	GitCommitSigningConfigurationResourceName   = "git_commit_signing_configuration"
	GitCommitSigningConfigurationDataSourceName = "git_commit_signing_configuration"
)

// Octopus keeps one git commit signing configuration per instance and addresses
// it by its route rather than by an ID it allocates - the document it stores is
// reported without one - so this resource gives that document the same ID in
// every state it holds.
const GitCommitSigningConfigurationID = "git-commit-signing"

type GitCommitSigningConfigurationResourceModel struct {
	AddCoAuthorTrailer types.Bool   `tfsdk:"add_co_author_trailer"`
	Algorithm          types.String `tfsdk:"algorithm"`
	CommitterEmail     types.String `tfsdk:"committer_email"`
	CommitterName      types.String `tfsdk:"committer_name"`
	Created            types.String `tfsdk:"created"`
	Expires            types.String `tfsdk:"expires"`
	HasSigningKey      types.Bool   `tfsdk:"has_signing_key"`
	KeyID              types.String `tfsdk:"key_id"`
	KeyLength          types.Int64  `tfsdk:"key_length"`
	SigningKey         types.String `tfsdk:"signing_key"`

	ResourceModel
}

type GitCommitSigningConfigurationDataSourceModel struct {
	AddCoAuthorTrailer types.Bool   `tfsdk:"add_co_author_trailer"`
	Algorithm          types.String `tfsdk:"algorithm"`
	CommitterEmail     types.String `tfsdk:"committer_email"`
	CommitterName      types.String `tfsdk:"committer_name"`
	Created            types.String `tfsdk:"created"`
	Expires            types.String `tfsdk:"expires"`
	HasSigningKey      types.Bool   `tfsdk:"has_signing_key"`
	ID                 types.String `tfsdk:"id"`
	KeyID              types.String `tfsdk:"key_id"`
	KeyLength          types.Int64  `tfsdk:"key_length"`
}

type GitCommitSigningConfigurationSchema struct{}

var _ EntitySchema = GitCommitSigningConfigurationSchema{}

func (s GitCommitSigningConfigurationSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(GitCommitSigningConfigurationResourceDescription) + " There is one git commit signing configuration per Octopus Deploy instance, it is system wide, so it belongs to no space, and Octopus signs the commits it writes back to version control with the key it holds. A private key is written but never reported, so this resource keeps the key it wrote and reports the committer and the details of the key, which Octopus reads from the key itself. Destroying this resource drops the signing key it wrote and leaves the trailer flag the instance holds in place: Octopus offers no way of removing the configuration itself, and a key the instance holds that this resource never wrote is left alone.",
		Attributes: map[string]resourceSchema.Attribute{
			"add_co_author_trailer": resourceSchema.BoolAttribute{
				Description: "Whether Octopus adds a `Co-authored-by` trailer naming the committer to the commits it writes back to version control. Octopus requires a value for this flag with every request it accepts, so the provider always writes one: leaving this attribute out keeps the value the instance already holds, which is what a configuration writing a key alone, or one imported onto an instance that has a flag of its own, is left with.",
				Optional:    true,
				Computed:    true,
			},
			"algorithm": resourceSchema.StringAttribute{
				Description: "The algorithm of the key Octopus signs with, which it reads from the key rather than being told, and reports nothing for when no key is held.",
				Computed:    true,
			},
			"committer_email": resourceSchema.StringAttribute{
				Description: "The email address Octopus commits as, which it reads from the key it holds and stores beside it, so it is reported for as long as that key is held and is nothing at all when no key is held. Octopus commits as an unknown author when the key names no email address of its own.",
				Computed:    true,
			},
			"committer_name": resourceSchema.StringAttribute{
				Description: "The name Octopus commits as, which it reads from the key it holds and stores beside it, so it is reported for as long as that key is held and is nothing at all when no key is held. Octopus commits as `Unknown Author` when no name is stored.",
				Computed:    true,
			},
			"created": resourceSchema.StringAttribute{
				Description: "When the key Octopus signs with was created, which Octopus reads from the key and reports as an RFC 3339 date and time, and reports nothing for when no key is held.",
				Computed:    true,
			},
			"expires": resourceSchema.StringAttribute{
				Description: "When the key Octopus signs with expires, which Octopus reads from the key and reports as an RFC 3339 date and time. Nothing is reported for it when the key never expires, and nothing is reported for it when no key is held, so a state naming no expiry cannot tell those two apart. The plan and the state warn when the reported expiry is in the past, because Octopus accepts an expired key and stores it, and fails every commit it writes back to version control while it holds one.",
				Computed:    true,
			},
			"has_signing_key": resourceSchema.BoolAttribute{
				Description: "Whether Octopus holds a private key to sign its commits with. A configuration this resource imports or writes no key for reports whatever key the instance already holds, because Octopus changes nothing about the key a request says nothing about.",
				Computed:    true,
			},
			"id": resourceSchema.StringAttribute{
				Description: "The ID this resource gives the configuration of the instance. Octopus addresses that configuration by its route and reports no ID of its own for it, so this attribute, and the ID this resource is imported by, is the same for every instance.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseNonNullStateForUnknown(),
				},
			},
			"key_id": resourceSchema.StringAttribute{
				Description: "The ID of the key Octopus signs with, which Octopus reads from the key and reports in upper case hexadecimal, and reports nothing for when no key is held. This is the ID a Git host reads from the public key this instance publishes, so it is the ID a user matches a key against when they check a signed commit.",
				Computed:    true,
			},
			"key_length": resourceSchema.Int64Attribute{
				Description: "The length in bits of the key Octopus signs with, which Octopus reads from the key and reports nothing for when no key is held.",
				Computed:    true,
			},
			"signing_key": resourceSchema.StringAttribute{
				Description: "The ASCII armored private key Octopus signs its commits with. Octopus reads a signing key out of what it is given and signs something with it before it stores it, so a key it cannot use is refused and nothing about the configuration changes. The name and email address the key carries become the committer of every commit this instance writes, which is why no other attribute names them. A UTF-8 byte order mark and the white space around the key are removed before the key is sent, because Octopus reads a signing key as ASCII and refuses a key either of them hides the `-----BEGIN` line from, and a key carrying any other character outside ASCII is refused while planning. Octopus never reports a private key, so this attribute holds only what was written to it: leaving it out leaves a key of the instance that this resource never wrote exactly where it is, and drops a key this resource wrote, which is also what naming an empty value or one of nothing but white space asks for, because an empty private key is a key Octopus cannot use and a key can only be replaced by another one. Destroying this resource drops the key this resource wrote.",
				Optional:    true,
				Sensitive:   true,
				Validators: []validator.String{
					gitCommitSigningASCIIKeyValidator{},
				},
			},
		},
	}
}

func (s GitCommitSigningConfigurationSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(GitCommitSigningConfigurationResourceDescription + "s. There is one git commit signing configuration per Octopus Deploy instance, it is system wide, so it belongs to no space and a space does not narrow it, and Octopus answers with it whether or not a signing key has ever been written to it. A private key is never reported, so what this data source tells of a key is what Octopus read from it"),
		Attributes: map[string]datasourceSchema.Attribute{
			"add_co_author_trailer": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus adds a `Co-authored-by` trailer naming the committer to the commits it writes back to version control.",
				Computed:    true,
			},
			"algorithm": datasourceSchema.StringAttribute{
				Description: "The algorithm of the key Octopus signs with, or nothing when it holds no key.",
				Computed:    true,
			},
			"committer_email": datasourceSchema.StringAttribute{
				Description: "The email address Octopus commits as, which it took from the key it holds, or nothing when it holds no key.",
				Computed:    true,
			},
			"committer_name": datasourceSchema.StringAttribute{
				Description: "The name Octopus commits as, which it took from the key it holds, or nothing when it holds no key.",
				Computed:    true,
			},
			"created": datasourceSchema.StringAttribute{
				Description: "When the key Octopus signs with was created, as an RFC 3339 date and time, or nothing when it holds no key.",
				Computed:    true,
			},
			"expires": datasourceSchema.StringAttribute{
				Description: "When the key Octopus signs with expires, as an RFC 3339 date and time, or nothing when the key never expires or Octopus holds no key at all.",
				Computed:    true,
			},
			"has_signing_key": datasourceSchema.BoolAttribute{
				Description: "Whether Octopus holds a private key to sign its commits with.",
				Computed:    true,
			},
			"id": datasourceSchema.StringAttribute{
				Description: "The ID the instance is addressed by for its git commit signing configuration, which Octopus reports as none, so it is the same for every instance.",
				Computed:    true,
			},
			"key_id": datasourceSchema.StringAttribute{
				Description: "The ID of the key Octopus signs with, in upper case hexadecimal, or nothing when it holds no key.",
				Computed:    true,
			},
			"key_length": datasourceSchema.Int64Attribute{
				Description: "The length in bits of the key Octopus signs with, or nothing when it holds no key.",
				Computed:    true,
			},
		},
	}
}
