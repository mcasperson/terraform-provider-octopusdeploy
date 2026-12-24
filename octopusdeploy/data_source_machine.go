package octopusdeploy

import (
	"fmt"
	"strconv"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceMachine() *schema.Resource {
	return &schema.Resource{
		DeprecationMessage: "use a machine-specific data resource instead",
		Read:               dataMachineReadByName,
		Schema: map[string]*schema.Schema{
			"name": {
				Required: true,
				Type:     schema.TypeString,
			},
			"space_id": {
				Computed:    true,
				Description: "The ID of the space that holds the machine. Defaults to the space of the provider.",
				Optional:    true,
				Type:        schema.TypeString,
			},
			"endpoint_communicationstyle": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_id": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_proxyid": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_thumbprint": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_uri": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_tentacleversiondetails_upgradelocked": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_tentacleversiondetails_upgraderequired": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_tentacleversiondetails_upgradesuggested": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"endpoint_tentacleversiondetails_version": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"environments": {
				Computed: true,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Type:     schema.TypeList,
			},
			"haslatestcalamari": {
				Computed: true,
				Type:     schema.TypeBool,
			},
			"isdisabled": {
				Computed: true,
				Type:     schema.TypeBool,
			},
			"isinprocess": {
				Computed: true,
				Type:     schema.TypeBool,
			},
			"machinepolicy": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"roles": {
				Computed: true,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Type:     schema.TypeList,
			},
			"status": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"statussummary": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"tenanteddeploymentparticipation": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"tenantids": {
				Computed: true,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Type:     schema.TypeList,
			},
			"tenanttags": {
				Computed: true,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Type:     schema.TypeList,
			},
			"thumbprint": {
				Computed: true,
				Type:     schema.TypeString,
			},
			"uri": {
				Computed: true,
				Type:     schema.TypeString,
			},
		},
	}
}

func dataMachineReadByName(d *schema.ResourceData, m interface{}) error {
	client := m.(*client.Client)

	machineName := d.Get("name").(string)
	existingMachines, err := machines.Get(client, d.Get("space_id").(string), machines.MachinesQuery{Name: machineName})
	if err != nil {
		return fmt.Errorf("error reading machine with name %s: %s", machineName, err.Error())
	}

	for _, machine := range existingMachines.Items {
		if machine.Name == machineName {
			endpointResource, err := machines.ToEndpointResource(machine.Endpoint)
			if err != nil {
				return err
			}

			if err := setAttributes(d, map[string]interface{}{
				"endpoint_communicationstyle": machine.Endpoint.GetCommunicationStyle(),
				"endpoint_id":                 endpointResource.GetID(),
				"endpoint_proxyid":            endpointResource.ProxyID,
			}); err != nil {
				return err
			}
			if tvd := endpointResource.TentacleVersionDetails; tvd != nil {
				if err := setAttributes(d, map[string]interface{}{
					"endpoint_tentacleversiondetails_upgradelocked":    strconv.FormatBool(tvd.UpgradeLocked),
					"endpoint_tentacleversiondetails_upgraderequired":  strconv.FormatBool(tvd.UpgradeRequired),
					"endpoint_tentacleversiondetails_upgradesuggested": strconv.FormatBool(tvd.UpgradeSuggested),
					"endpoint_tentacleversiondetails_version":          tvd.Version,
				}); err != nil {
					return err
				}
			}
			if err := d.Set("endpoint_thumbprint", endpointResource.Thumbprint); err != nil {
				return err
			}
			if endpointResource.URI != nil {
				if err := d.Set("endpoint_uri", endpointResource.URI.String()); err != nil {
					return err
				}
			}
			if err := setAttributes(d, map[string]interface{}{
				"environments":                    machine.EnvironmentIDs,
				"haslatestcalamari":               machine.HasLatestCalamari,
				"isdisabled":                      machine.IsDisabled,
				"isinprocess":                     machine.IsInProcess,
				"machinepolicy":                   machine.MachinePolicyID,
				"roles":                           machine.Roles,
				"space_id":                        machine.SpaceID,
				"status":                          machine.Status,
				"statussummary":                   machine.StatusSummary,
				"tenanteddeploymentparticipation": machine.TenantedDeploymentMode,
				"tenantids":                       machine.TenantIDs,
				"tenanttags":                      machine.TenantTags,
				"thumbprint":                      machine.Thumbprint,
				"uri":                             machine.URI,
			}); err != nil {
				return err
			}
			d.SetId(machine.GetID())

			return nil
		}
	}

	return nil
}
