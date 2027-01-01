package octopusdeploy_framework

import (
	"context"
	"flag"
	"log"
	"os"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/OctopusSolutionsEngineering/OctopusTerraformTestFramework/v2/octoclient"
	"github.com/OctopusSolutionsEngineering/OctopusTerraformTestFramework/v2/test"
	"github.com/testcontainers/testcontainers-go"
)

var createSharedContainer = flag.Bool("createSharedContainer", false, "Set to true to run integration tests in containers")

var octoContainer *test.OctopusContainer
var octoClient *client.Client
var network testcontainers.Network
var sqlServerContainer *test.MysqlContainer
var err error
var customTestEnvironment = map[string]string{}

func TestMain(m *testing.M) {
	flag.Parse() // Parse the flags
	configureTestRun()
	err := os.Setenv("TF_ACC", "1")
	if err != nil {
		log.Printf("Failed to set OCTOPUS_URL env: (%s)", err.Error())
		return
	}
	if *createSharedContainer {

		testFramework := test.OctopusContainerTest{
			CustomEnvironment: map[string]string{
				"OCTOPUS__FeatureToggles__DeploymentFreezeByTenantFeatureToggle":  "true",
				"OCTOPUS__FeatureToggles__ExternalOidcFeedsFeatureToggle":         "true",
				"OCTOPUS__FeatureToggles__OidcClaimConditionsFeatureToggle":       "true",
				"OCTOPUS__FeatureToggles__RateLimitingV2FeatureToggle":            "true",
				"OCTOPUS__FeatureToggles__WebhookTriggersFeatureToggle":           "true",
				"OCTOPUS__FeatureToggles__GitLabIntegrationFeatureToggle":         "true",
				"OCTOPUS__FeatureToggles__DeprecationsConfigurationFeatureToggle": "true",
				"DISABLE_RATE_LIMITING": "Y",
			},
		}

		octoContainer, octoClient, sqlServerContainer, network, err = testFramework.ArrangeContainer()
		if err != nil {
			log.Fatalf("Failed to arrange containers: (%s)", err.Error())
			return
		}

		err := os.Setenv("OCTOPUS_URL", octoContainer.URI)
		if err != nil {
			log.Fatalf("Failed to set OCTOPUS_URL env: (%s)", err.Error())
			return
		}
		err = os.Setenv("OCTOPUS_APIKEY", test.ApiKey)
		if err != nil {
			log.Fatalf("Failed to set OCTOPUS_APIKEY env: (%s)", err.Error())
			return
		}
		if err := cacheStartupDocuments(octoContainer.URI); err != nil {
			log.Fatalf("Failed to parse the address of the server: (%s)", err.Error())
		}
		// The writes of this client have to go through the cache.
		octoClient, err = octoclient.CreateClient(octoContainer.URI, "", test.ApiKey)
		if err != nil {
			log.Fatalf("Failed to create client: (%s)", err.Error())
		}
		stopTelemetry(octoClient)
		code := m.Run()
		ctx := context.Background()

		// Waiting for the container logs to clear.
		time.Sleep(10000 * time.Millisecond)
		err = testFramework.CleanUp(ctx, octoContainer, sqlServerContainer, network)

		if err != nil {
			log.Printf("Failed to clean up containers: (%s)", err.Error())
			panic(m)
		}

		log.Printf("Exit code: (%d)", code)
		os.Exit(code)
	} else {
		restoreTelemetry := func() {}
		if os.Getenv("TF_ACC_LOCAL") != "" {
			var url = os.Getenv("OCTOPUS_URL")
			var apikey = os.Getenv("OCTOPUS_APIKEY")
			if err := cacheStartupDocuments(url); err != nil {
				log.Printf("Failed to parse the address of the server: (%s)", err.Error())
				panic(m)
			}
			octoClient, err = octoclient.CreateClient(url, "", apikey)
			if err != nil {
				log.Printf("Failed to create client: (%s)", err.Error())
				panic(m)
			}
			octoContainer = &test.OctopusContainer{
				Container: nil,
				URI:       url,
			}
			restoreTelemetry = stopTelemetry(octoClient)
		}
		code := m.Run()
		restoreTelemetry()
		os.Exit(code)
	}
}
