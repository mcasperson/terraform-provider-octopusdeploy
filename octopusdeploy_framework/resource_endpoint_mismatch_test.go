package octopusdeploy_framework

import (
	"fmt"
	"net/url"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/environments"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workerpools"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// endpointArguments holds the arguments that each deployment target and worker needs besides its name.
var endpointArguments = map[string]string{
	"octopusdeploy_aws_ecs_cluster_deployment_target":              "cluster_name = \"c\"\nregion = \"us-east-1\"",
	"octopusdeploy_azure_service_fabric_cluster_deployment_target": `connection_endpoint = "c"`,
	"octopusdeploy_azure_web_app_deployment_target":                "account_id = \"Accounts-1\"\nresource_group_name = \"r\"\nweb_app_name = \"w\"",
	"octopusdeploy_cloud_region_deployment_target":                 "",
	"octopusdeploy_kubernetes_agent_deployment_target":             "uri = \"poll://a/\"\nthumbprint = \"A\"",
	"octopusdeploy_kubernetes_cluster_deployment_target":           "cluster_url = \"https://a\"\npod_authentication {\n  token_path = \"/t\"\n}",
	"octopusdeploy_listening_tentacle_deployment_target":           "tentacle_url = \"https://a:10933/\"\nthumbprint = \"A\"",
	"octopusdeploy_offline_package_drop_deployment_target":         "applications_directory = \"/a\"\nworking_directory = \"/w\"",
	"octopusdeploy_polling_tentacle_deployment_target":             "tentacle_url = \"poll://a/\"\nthumbprint = \"A\"",
	"octopusdeploy_ssh_connection_deployment_target":               "account_id = \"Accounts-1\"\nfingerprint = \"f\"\nhost = \"h\"",
	"octopusdeploy_kubernetes_agent_worker":                        "uri = \"poll://a/\"\nthumbprint = \"A\"",
	"octopusdeploy_listening_tentacle_worker":                      "uri = \"https://a:10933/\"\nthumbprint = \"A\"\nmachine_policy_id = \"MachinePolicies-1\"",
	"octopusdeploy_polling_tentacle_worker":                        "uri = \"poll://a/\"\nthumbprint = \"A\"\nmachine_policy_id = \"MachinePolicies-1\"",
	"octopusdeploy_ssh_connection_worker":                          "account_id = \"Accounts-1\"\nfingerprint = \"f\"\nhost = \"h\"\nport = 22\ndotnet_platform = \"linux-x64\"\nmachine_policy_id = \"MachinePolicies-1\"",
}

func importedEndpoint(resourceType, spaceID, id, scope, style string) resource.TestStep {
	return resource.TestStep{
		Config: fmt.Sprintf("provider \"octopusdeploy\" {\n  space_id = %q\n}\n\nresource %q \"test\" {\n  name = \"mismatch\"\n%s\n%s\n}",
			spaceID, resourceType, scope, endpointArguments[resourceType]),
		ResourceName:  resourceType + ".test",
		ImportState:   true,
		ImportStateId: id,
		ExpectError:   regexp.MustCompile(id + `\s+has\s+the\s+communication\s+style\s+` + style),
	}
}

// Issue #286: importing the ID of a target or worker of another kind crashed the provider or took the target over.
func TestAccImportRefusesAnotherKindOfEndpoint(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	environment, err := environments.Add(space.Client, environments.NewEnvironment("Mismatch"))
	require.NoError(t, err)
	pool, err := workerpools.Add(space.Client, workerpools.NewStaticWorkerPool("Mismatch"))
	require.NoError(t, err)

	target := func(name string, endpoint machines.IEndpoint) string {
		created, err := machines.Add(space.Client, machines.NewDeploymentTarget(name, endpoint, []string{environment.GetID()}, []string{"web"}))
		require.NoError(t, err)
		return created.GetID()
	}
	region := target("Region", machines.NewCloudRegionEndpoint())
	uri, err := url.Parse("https://localhost:10933/")
	require.NoError(t, err)
	tentacle := target("Tentacle", machines.NewListeningTentacleEndpoint(uri, "A"))

	newWorker := machines.NewWorker("Tentacle", machines.NewListeningTentacleEndpoint(uri, "A"))
	newWorker.WorkerPoolIDs = []string{pool.GetID()}
	worker, err := workers.Add(space.Client, newWorker)
	require.NoError(t, err)

	const targetScope, workerScope = "environments = [\"Environments-1\"]\nroles = [\"web\"]", `worker_pool_ids = ["WorkerPools-1"]`
	var steps []resource.TestStep
	for resourceType := range endpointArguments {
		isWorker := regexp.MustCompile("_worker$").MatchString(resourceType)
		switch {
		case isWorker && resourceType != "octopusdeploy_listening_tentacle_worker":
			steps = append(steps, importedEndpoint(resourceType, space.ID, worker.GetID(), workerScope, "TentaclePassive"))
		case resourceType == "octopusdeploy_cloud_region_deployment_target":
			steps = append(steps, importedEndpoint(resourceType, space.ID, tentacle, targetScope, "TentaclePassive"))
		case !isWorker:
			steps = append(steps, importedEndpoint(resourceType, space.ID, region, targetScope, "None"))
		}
	}
	require.Len(t, steps, len(endpointArguments)-1)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// Changing the kind of authentication left the old one in Octopus, or was not planned at all, and a kind that was changed
// in Octopus was not noticed. An empty block crashed the provider, and a refused update was kept in the state.
func TestAccKubernetesClusterAuthenticationKinds(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	const target = "octopusdeploy_kubernetes_cluster_deployment_target.test"
	const pod = "pod_authentication {\n    token_path = \"/token\"\n  }"
	const token = "authentication {\n    account_id = octopusdeploy_token_account.test.id\n  }"
	const google = "gcp_account_authentication {\n    account_id = \"\"\n    cluster_name = \"c\"\n    project = \"p\"\n    region = \"r\"\n    use_vm_service_account = true\n  }"
	config := func(authentication, extra string) string {
		return fmt.Sprintf(`
provider "octopusdeploy" {
  space_id = %q
}

resource "octopusdeploy_environment" "test" {
  name = "Kubernetes"
}

resource "octopusdeploy_token_account" "test" {
  name  = "Kubernetes"
  token = "secret"
}

resource "octopusdeploy_kubernetes_cluster_deployment_target" "test" {
  name         = "Kubernetes"
  environments = [octopusdeploy_environment.test.id]
  roles        = ["web"]
  cluster_url  = "https://cluster.example.com"
  %s
  %s
}`, space.ID, authentication, extra)
	}

	var targetID, accountID string
	held := func(expected string, block string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{readFailureID(target, &targetID), readFailureID("octopusdeploy_token_account.test", &accountID),
			func(*terraform.State) error {
				machine, err := machines.GetByID(space.Client, space.ID, targetID)
				if err != nil {
					return err
				}
				if kind := machine.Endpoint.(*machines.KubernetesEndpoint).Authentication.GetAuthenticationType(); kind != expected {
					return fmt.Errorf("Octopus holds %s, expected %s", kind, expected)
				}
				return nil
			}}
		for _, name := range []string{"authentication", "pod_authentication", "gcp_account_authentication"} {
			count := "0"
			if name == block {
				count = "1"
			}
			checks = append(checks, resource.TestCheckResourceAttr(target, name+".#", count))
		}
		return resource.ComposeTestCheckFunc(checks...)
	}
	updated := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(target, plancheck.ResourceActionUpdate)}}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config("authentication {}", ""), ExpectError: regexp.MustCompile(`Account\s+or\s+certificate\s+must\s+be\s+defined`)},
			{Config: config("pod_authentication {\n    token_path = \"\"\n  }", ""), ExpectError: regexp.MustCompile(`Token\s+file\s+path\s+name\s+must\s+be\s+defined`)},
			{Config: config(pod, ""), Check: held("KubernetesPodService", "pod_authentication")},
			{Config: config(token, ""), ConfigPlanChecks: updated, Check: held("KubernetesStandard", "authentication")},
			{Config: config(google, ""), ConfigPlanChecks: updated, Check: held("KubernetesGoogleCloud", "gcp_account_authentication")},
			{Config: config(pod, ""), ConfigPlanChecks: updated, Check: held("KubernetesPodService", "pod_authentication")},
			{
				PreConfig: func() {
					machine, err := machines.GetByID(space.Client, space.ID, targetID)
					require.NoError(t, err)
					standard := machines.NewKubernetesStandardAuthentication("KubernetesStandard")
					standard.AccountID = accountID
					machine.Endpoint.(*machines.KubernetesEndpoint).Authentication = standard
					_, err = machines.Update(space.Client, machine)
					require.NoError(t, err)
				},
				Config:           config(pod, ""),
				ConfigPlanChecks: updated,
				Check:            held("KubernetesPodService", "pod_authentication"),
			},
			{
				Config:      config(pod, "namespace = \"refused\"\n  tenanted_deployment_participation = \"Tenanted\""),
				ExpectError: regexp.MustCompile(`refuses without tenants and tenant tags`),
			},
			{
				Config:           config(pod, `namespace = "refused"`),
				ConfigPlanChecks: updated,
				Check:            resource.TestCheckResourceAttr(target, "namespace", "refused"),
			},
		},
	})
}
