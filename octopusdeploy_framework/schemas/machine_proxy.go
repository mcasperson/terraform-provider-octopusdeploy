package schemas

import (
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/util"
	datasourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type MachineProxyResourceModel struct {
	SpaceID  types.String `tfsdk:"space_id"`
	Name     types.String `tfsdk:"name"`
	Host     types.String `tfsdk:"host"`
	Username types.String `tfsdk:"username"`
	Port     types.Int32  `tfsdk:"port"`
	Password types.String `tfsdk:"password"`
	ResourceModel
}

type MachineProxyDataSourceModel struct {
	ID          types.String           `tfsdk:"id"`
	SpaceID     types.String           `tfsdk:"space_id"`
	IDs         types.List             `tfsdk:"ids"`
	PartialName types.String           `tfsdk:"partial_name"`
	Skip        types.Int64            `tfsdk:"skip"`
	Take        types.Int64            `tfsdk:"take"`
	Proxies     []ProxyDatasourceModel `tfsdk:"machine_proxies"`
}

type ProxyDatasourceModel struct {
	ID       types.String `tfsdk:"id"`
	SpaceID  types.String `tfsdk:"space_id"`
	Name     types.String `tfsdk:"name"`
	Host     types.String `tfsdk:"host"`
	Username types.String `tfsdk:"username"`
	Port     types.Int32  `tfsdk:"port"`
}

const (
	MachineProxyResourceName   = "machine_proxy"
	MachineProxyDataSourceName = "machine_proxies"
)

type MachineProxySchema struct{}

var _ EntitySchema = MachineProxySchema{}

func (p MachineProxySchema) GetResourceSchema() resourceSchema.Schema {
	name := GetNameResourceSchema(true).(resourceSchema.StringAttribute)
	name.Description = "The name of this machine proxy. Octopus trims the surrounding whitespace from it and names are unique within a space ignoring case, so the provider refuses a padded, blank, over-long or reserved (`all`) name while planning."
	name.Validators = append(name.Validators, machineProxyNameValidator{})

	spaceID := GetSpaceIdResourceSchema(MachineProxyResourceName).(resourceSchema.StringAttribute)
	spaceID.Description = "The space ID associated with this machine proxy. Octopus cannot move a proxy to another space, so changing it replaces the proxy; a space ID that differs only in case is kept as written."
	spaceID.PlanModifiers = append(spaceID.PlanModifiers, replaceUnlessEqualFold("Replaces the proxy when the space changes."))

	return resourceSchema.Schema{
		Description: "This resource manages machine proxies in Octopus Deploy. Destroying a proxy removes it from every deployment target and worker that uses it.",
		Attributes: map[string]resourceSchema.Attribute{
			"id":       GetIdResourceSchema(),
			"space_id": spaceID,
			"name":     name,
			"host": util.ResourceString().
				Required().
				Description("Hostname of the proxy server, without a protocol or a port; the port is the `port` attribute. Octopus trims the surrounding whitespace from it and stores the host as written, even with a protocol, a port or white space in it, which leaves every machine using the proxy unable to reach it, so the provider refuses those values while planning.").
				Validators(machineProxyHostValidator{}).
				Build(),
			"username": util.ResourceString().
				Required().
				Description("Username of the proxy server. Octopus stores a blank username as no username at all and clears the password with it, so the provider refuses a blank username while planning.").
				Validators(machineProxyUsernameValidator{}).
				Build(),
			"password": util.ResourceString().
				Required().
				Description("Password of the proxy server. Octopus never returns it, so a password changed outside Terraform is invisible to a plan and an import reads every attribute except this one; the next apply writes the configured password back. A blank password stores the proxy without credentials, which this required attribute cannot express, so the provider refuses it while planning.").
				Sensitive().
				Validators(machineProxyPasswordValidator{}).
				PlanModifiers(stringplanmodifier.UseNonNullStateForUnknown()).
				Build(),
			"port": util.ResourceInt32().
				Optional().
				Computed().
				Default(int32(80)).
				Description("The port number for the proxy server, between 1 and 65535, defaulting to 80 when omitted. Octopus stores port 0 without a word, but no machine can reach a proxy on it, and the client library drops a 0 before the request is sent, so the provider refuses it while planning.").
				Validators(machineProxyPortValidator{}).
				Build(),
		},
	}
}

func (p MachineProxySchema) GetDatasourceSchema() datasourceSchema.Schema {
	return datasourceSchema.Schema{
		Description: "Provides information about existing Octopus Deploy machine proxies.",
		Attributes: map[string]datasourceSchema.Attribute{
			"id":              util.DataSourceString().Computed().Description("An auto-generated identifier that includes the timestamp when this data source was last modified.").Build(),
			"space_id":        util.DataSourceString().Optional().Description("A Space ID to filter by. Will revert what is specified on the provider if not set").Build(),
			"ids":             GetQueryIDsDatasourceSchema(),
			"partial_name":    GetQueryPartialNameDatasourceSchema(),
			"skip":            GetQuerySkipDatasourceSchema(),
			"take":            GetQueryTakeDatasourceSchema(),
			"machine_proxies": getMachineProxiesDataSourceAttribute(),
		},
	}
}

func getMachineProxiesDataSourceAttribute() datasourceSchema.ListNestedAttribute {
	return datasourceSchema.ListNestedAttribute{
		Description: "A list of machine proxies that match the filter(s).",
		Computed:    true,
		Optional:    false,
		NestedObject: datasourceSchema.NestedAttributeObject{
			Attributes: map[string]datasourceSchema.Attribute{
				"id": util.DataSourceString().Computed().Build(),
				"space_id": util.DataSourceString().
					Computed().
					Description("The space ID associated with this machine proxy.").
					Build(),
				"name": util.DataSourceString().Computed().Build(),
				"host": util.DataSourceString().
					Computed().
					Description("DNS hostname of the proxy server").
					Build(),
				"username": util.DataSourceString().
					Computed().
					Description("Username for the proxy server").
					Build(),
				"port": util.DataSourceInt64().
					Computed().
					Description("The port number for the proxy server.").
					Build(),
			},
		},
	}
}
