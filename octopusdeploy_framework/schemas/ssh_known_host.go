package schemas

import (
	"regexp"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const SSHKnownHostResourceDescription = "SSH known host"

const (
	SSHKnownHostResourceName   = "ssh_known_host"
	SSHKnownHostDataSourceName = "ssh_known_hosts"
)

// sshKnownHostFieldPattern rejects whitespace and the hash character. Octopus
// assembles the three parts of a known host into a single entry before parsing
// it, and its parser splits that entry on spaces and discards everything from a
// hash onwards, so a part carrying either would silently change what is stored.
var sshKnownHostFieldPattern = regexp.MustCompile(`^[^\s#]+$`)

type SSHKnownHostResourceModel struct {
	Host      types.String `tfsdk:"host"`
	KeyType   types.String `tfsdk:"key_type"`
	PublicKey types.String `tfsdk:"public_key"`

	ResourceModel
}

type SSHKnownHostsDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	IDs           types.List   `tfsdk:"ids"`
	Host          types.String `tfsdk:"host"`
	PartialName   types.String `tfsdk:"partial_name"`
	Skip          types.Int64  `tfsdk:"skip"`
	Take          types.Int64  `tfsdk:"take"`
	SSHKnownHosts types.List   `tfsdk:"ssh_known_hosts"`
}

type SSHKnownHostSchema struct{}

var _ EntitySchema = SSHKnownHostSchema{}

func (s SSHKnownHostSchema) GetResourceSchema() resourceSchema.Schema {
	return resourceSchema.Schema{
		Description: util.GetResourceSchemaDescription(SSHKnownHostResourceDescription),
		Attributes: map[string]resourceSchema.Attribute{
			"id": GetIdResourceSchema(),
			"host": resourceSchema.StringAttribute{
				Description: "The host the key belongs to, written the way a known_hosts file writes it, which means a bracketed host and port - such as `[ssh.github.com]:443` - when the port is not the default. Octopus compares hosts without regard to case, and keeps the casing of the first entry it stores.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					replaceUnlessEqualFold("Replaces the known host when the host changes."),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(sshKnownHostFieldPattern, "cannot contain whitespace or a hash"),
					sshKnownHostHostValidator{},
				},
			},
			"key_type": resourceSchema.StringAttribute{
				Description: "The type of the key, which is the second field of a known_hosts entry, such as `ssh-rsa`, `ssh-ed25519` or `ecdsa-sha2-nistp256`. It must name the algorithm inside `public_key`. Octopus compares key types without regard to case, and keeps the casing of the first entry it stores.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					replaceUnlessEqualFold("Replaces the known host when the key type changes."),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(sshKnownHostFieldPattern, "cannot contain whitespace or a hash"),
					sshKnownHostKeyTypeValidator{},
				},
			},
			"public_key": resourceSchema.StringAttribute{
				Description: "The base64 encoded public key, which is the third field of a known_hosts entry. Octopus compares keys exactly, so a different key for the same host is a second known host rather than a change to the first.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					sshKnownHostPublicKeyValidator{},
				},
			},
		},
	}
}

func (s SSHKnownHostSchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: util.GetDataSourceDescription(SSHKnownHostResourceDescription + "s"),
		Attributes: map[string]datasourceSchema.Attribute{
			"id":   GetIdDatasourceSchema(true),
			"ids":  GetQueryIDsDatasourceSchema(),
			"skip": GetQuerySkipDatasourceSchema(),
			"take": GetQueryTakeDatasourceSchema(),
			"host": datasourceSchema.StringAttribute{
				Description: "A filter to search by the whole host. Octopus compares hosts without regard to case, and the provider applies this itself because the endpoint only answers with hosts that contain the value it is given.",
				Optional:    true,
			},
			"partial_name": datasourceSchema.StringAttribute{
				Description: "A filter to search by part of a host, which Octopus matches without regard to case. Use `host` to match one host exactly.",
				Optional:    true,
			},
			"ssh_known_hosts": datasourceSchema.ListNestedAttribute{
				Description: "Provides information about existing SSH known hosts.",
				Computed:    true,
				NestedObject: datasourceSchema.NestedAttributeObject{
					Attributes: map[string]datasourceSchema.Attribute{
						"id": GetIdDatasourceSchema(true),
						"host": datasourceSchema.StringAttribute{
							Description: "The host the key belongs to.",
							Computed:    true,
						},
						"key_type": datasourceSchema.StringAttribute{
							Description: "The type of the key.",
							Computed:    true,
						},
						"public_key": datasourceSchema.StringAttribute{
							Description: "The base64 encoded public key.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// SSHKnownHostObjectType is the attribute type of a single element of the
// ssh_known_hosts list exposed by the data source.
func SSHKnownHostObjectType() map[string]attr.Type {
	return map[string]attr.Type{
		"id":         types.StringType,
		"host":       types.StringType,
		"key_type":   types.StringType,
		"public_key": types.StringType,
	}
}
