package octopusdeploy_framework

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/workers"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type pollingTentacleWorkerTestData struct {
	name       string
	isDisabled bool
	uri        string
	thumbprint string
}

func TestAccOctopusDeployPollingTentacleWorker(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_polling_tentacle_worker." + localName
	subscription := strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum))
	createData := pollingTentacleWorkerTestData{
		name:       acctest.RandStringFromCharSet(20, acctest.CharSetAlpha),
		uri:        "poll://" + subscription + "/",
		thumbprint: strconv.FormatInt(int64(acctest.RandIntRange(256, 4096)), 16),
	}
	updateData := pollingTentacleWorkerTestData{
		name:       createData.name + "-updated",
		uri:        "poll://" + subscription + "updated/",
		thumbprint: strconv.FormatInt(int64(acctest.RandIntRange(256, 4096)), 16),
		isDisabled: true,
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPollingTentacleWorkerCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPollingTentacleWorkerConfig(createData, localName, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(prefix, "id"),
					resource.TestCheckResourceAttr(prefix, "name", createData.name),
					resource.TestCheckResourceAttrSet(prefix, "machine_policy_id"),
					resource.TestCheckResourceAttr(prefix, "worker_pool_ids.#", "1"),
					resource.TestCheckResourceAttr(prefix, "uri", createData.uri),
					resource.TestCheckResourceAttr(prefix, "thumbprint", createData.thumbprint),
					resource.TestCheckResourceAttr(prefix, "is_disabled", "false"),
					testPollingTentacleWorkerExistsInOctopus(prefix, createData.uri, createData.thumbprint),
				),
			},
			{
				Config: testPollingTentacleWorkerConfig(updateData, localName, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(prefix, "name", updateData.name),
					resource.TestCheckResourceAttr(prefix, "worker_pool_ids.#", "2"),
					resource.TestCheckResourceAttr(prefix, "uri", updateData.uri),
					resource.TestCheckResourceAttr(prefix, "thumbprint", updateData.thumbprint),
					resource.TestCheckResourceAttr(prefix, "is_disabled", "true"),
					testPollingTentacleWorkerExistsInOctopus(prefix, updateData.uri, updateData.thumbprint),
				),
			},
			{
				ResourceName:      prefix,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccOctopusDeployPollingTentacleWorkerKeepsANormalisedUri writes the subscription URI the way Octopus does not
// answer it - upper-case host, no trailing slash - and asserts that the configuration is kept and re-applying is a
// no-op, rather than a permanent diff against "poll://<lowercase>/".
func TestAccOctopusDeployPollingTentacleWorkerKeepsANormalisedUri(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	prefix := "octopusdeploy_polling_tentacle_worker." + localName
	data := pollingTentacleWorkerTestData{
		name:       acctest.RandStringFromCharSet(20, acctest.CharSetAlpha),
		uri:        "poll://" + strings.ToUpper(acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)),
		thumbprint: strconv.FormatInt(int64(acctest.RandIntRange(256, 4096)), 16),
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testPollingTentacleWorkerCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testPollingTentacleWorkerConfig(data, localName, false),
				Check:  resource.TestCheckResourceAttr(prefix, "uri", data.uri),
			},
			{
				Config: testPollingTentacleWorkerConfig(data, localName, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(prefix, plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}

func TestAccDataSourcePollingTentacleWorkers(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	dataPrefix := "data.octopusdeploy_polling_tentacle_workers." + localName
	workerName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	uri := "poll://" + strings.ToLower(acctest.RandStringFromCharSet(20, acctest.CharSetAlphaNum)) + "/"

	config := fmt.Sprintf(`
		resource "octopusdeploy_machine_policy" "%[1]s" {
			name = "%[1]s policy"
		}

		resource "octopusdeploy_static_worker_pool" "%[1]s" {
			name        = "%[1]s pool"
			description = "Pool for the polling worker data source test"
			sort_order  = 98
		}

		resource "octopusdeploy_polling_tentacle_worker" "%[1]s_polling" {
			name              = "%[2]s"
			machine_policy_id = octopusdeploy_machine_policy.%[1]s.id
			worker_pool_ids   = [octopusdeploy_static_worker_pool.%[1]s.id]
			uri               = "%[3]s"
			thumbprint        = "abcdef"
		}

		resource "octopusdeploy_listening_tentacle_worker" "%[1]s_listening" {
			name              = "%[2]s listening"
			machine_policy_id = octopusdeploy_machine_policy.%[1]s.id
			worker_pool_ids   = [octopusdeploy_static_worker_pool.%[1]s.id]
			uri               = "https://polling-data-source.test/"
			thumbprint        = "fedcba"
		}

		data "octopusdeploy_polling_tentacle_workers" "%[1]s" {
			partial_name = "%[2]s"
			depends_on   = [
				octopusdeploy_polling_tentacle_worker.%[1]s_polling,
				octopusdeploy_listening_tentacle_worker.%[1]s_listening,
			]
		}
	`, localName, workerName, uri)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(dataPrefix, "id"),
					// the listening worker matches the partial name too; only the polling one may be answered
					resource.TestCheckResourceAttr(dataPrefix, "polling_tentacle_workers.#", "1"),
					resource.TestCheckResourceAttrPair(dataPrefix, "polling_tentacle_workers.0.id", "octopusdeploy_polling_tentacle_worker."+localName+"_polling", "id"),
					resource.TestCheckResourceAttr(dataPrefix, "polling_tentacle_workers.0.name", workerName),
					resource.TestCheckResourceAttr(dataPrefix, "polling_tentacle_workers.0.uri", uri),
					resource.TestCheckResourceAttr(dataPrefix, "polling_tentacle_workers.0.thumbprint", "abcdef"),
					resource.TestCheckResourceAttr(dataPrefix, "polling_tentacle_workers.0.worker_pool_ids.#", "1"),
				),
			},
		},
	})
}

func testPollingTentacleWorkerConfig(data pollingTentacleWorkerTestData, localName string, secondPool bool) string {
	pools := fmt.Sprintf("octopusdeploy_static_worker_pool.%s_1.id", localName)
	if secondPool {
		pools += fmt.Sprintf(", octopusdeploy_static_worker_pool.%s_2.id", localName)
	}

	return fmt.Sprintf(`
		resource "octopusdeploy_machine_policy" "%[1]s" {
			name = "Polling policy %[1]s"
		}

		resource "octopusdeploy_static_worker_pool" "%[1]s_1" {
			name        = "Polling pool 1 %[1]s"
			description = "First pool of polling workers"
			sort_order  = 44
		}

		resource "octopusdeploy_static_worker_pool" "%[1]s_2" {
			name        = "Polling pool 2 %[1]s"
			description = "Second pool of polling workers"
			sort_order  = 45
		}

		resource "octopusdeploy_polling_tentacle_worker" "%[1]s" {
			name              = "%[2]s"
			machine_policy_id = octopusdeploy_machine_policy.%[1]s.id
			worker_pool_ids   = [%[3]s]
			uri               = "%[4]s"
			thumbprint        = "%[5]s"
			is_disabled       = %[6]v
		}
	`, localName, data.name, pools, data.uri, data.thumbprint, data.isDisabled)
}

// testPollingTentacleWorkerExistsInOctopus reads the worker back through the API, so the test proves what Octopus
// stored rather than what Terraform recorded.
func testPollingTentacleWorkerExistsInOctopus(prefix string, expectedUri string, expectedThumbprint string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[prefix]
		if !ok {
			return fmt.Errorf("resource %s not found in state", prefix)
		}

		worker, err := workers.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("unable to read polling tentacle worker %s: %w", rs.Primary.ID, err)
		}
		endpoint, ok := worker.Endpoint.(*machines.PollingTentacleEndpoint)
		if !ok {
			return fmt.Errorf("worker %s has communication style %s, expected TentacleActive", rs.Primary.ID, worker.Endpoint.GetCommunicationStyle())
		}
		if endpoint.URI == nil || !pollingTentacleUrisEquivalent(expectedUri, endpoint.URI.String()) {
			return fmt.Errorf("worker %s has uri %v in Octopus, expected %s", rs.Primary.ID, endpoint.URI, expectedUri)
		}
		if endpoint.Thumbprint != expectedThumbprint {
			return fmt.Errorf("worker %s has thumbprint %s in Octopus, expected %s", rs.Primary.ID, endpoint.Thumbprint, expectedThumbprint)
		}
		return nil
	}
}

func testPollingTentacleWorkerCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_polling_tentacle_worker" {
			continue
		}

		worker, err := workers.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID)
		if err == nil && worker != nil {
			return fmt.Errorf("polling tentacle worker (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}
