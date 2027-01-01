package octopusdeploy_framework

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

type feedFixture struct {
	feedType  string
	arguments string
	// drift is an optional argument, and driftKey the property Octopus stores it in
	drift, driftKey string
}

const feedFixtureURI = `feed_uri = "https://example.org/feed"`

var feedFixtures = map[string]feedFixture{
	"octopusdeploy_artifactory_generic_feed":       {"ArtifactoryGeneric", feedFixtureURI + "\nrepository = \"repo\"", `layout_regex = "a"`, "LayoutRegex"},
	"octopusdeploy_aws_elastic_container_registry": {"AwsElasticContainerRegistry", "region = \"us-east-1\"\naccess_key = \"a\"\nsecret_key = \"b\"", "", ""},
	"octopusdeploy_azure_container_registry":       {"AzureContainerRegistry", feedFixtureURI, `registry_path = "a"`, "RegistryPath"},
	"octopusdeploy_docker_container_registry":      {"Docker", feedFixtureURI, `registry_path = "a"`, "RegistryPath"},
	"octopusdeploy_gcs_storage_feed":               {"GcsStorage", "use_service_account_key = true\nservice_account_json_key = \"a\"", `project = "a"`, "Project"},
	"octopusdeploy_github_repository_feed":         {"GitHub", feedFixtureURI, "username = \"a\"\npassword = \"b\"", "Username"},
	"octopusdeploy_google_container_registry":      {"GoogleContainerRegistry", feedFixtureURI, `registry_path = "a"`, "RegistryPath"},
	"octopusdeploy_helm_feed":                      {"Helm", feedFixtureURI, "username = \"a\"\npassword = \"b\"", "Username"},
	"octopusdeploy_maven_feed":                     {"Maven", feedFixtureURI, "username = \"a\"\npassword = \"b\"", "Username"},
	"octopusdeploy_npm_feed":                       {"Npm", feedFixtureURI, "username = \"a\"\npassword = \"b\"", "Username"},
	"octopusdeploy_nuget_feed":                     {"NuGet", feedFixtureURI, "username = \"a\"\npassword = \"b\"", "Username"},
	"octopusdeploy_oci_registry_feed":              {"OciRegistry", `feed_uri = "oci://example.org"`, "username = \"a\"\npassword = \"b\"", "Username"},
	"octopusdeploy_pypi_feed":                      {"PyPi", feedFixtureURI, "username = \"a\"\npassword = \"b\"", "Username"},
	"octopusdeploy_s3_feed":                        {"S3", "use_machine_credentials = false\naccess_key = \"a\"\nsecret_key = \"b\"", "", ""},
}

func feedFixtureConfig(resourceType, name string, extra ...string) string {
	return fmt.Sprintf("resource %q \"test\" {\n  name = %q\n%s\n%s\n}\n", resourceType, name, feedFixtures[resourceType].arguments, strings.Join(extra, "\n"))
}

func forEachFeed(t *testing.T, test func(t *testing.T, resourceType, name string)) {
	for resourceType := range feedFixtures {
		t.Run(strings.TrimPrefix(resourceType, "octopusdeploy_"), func(t *testing.T) {
			test(t, resourceType, acctest.RandStringFromCharSet(20, acctest.CharSetAlpha))
		})
	}
}

func feedTest(t *testing.T, name string, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy: func(*terraform.State) error {
			found, err := feeds.Get(octoClient, octoClient.GetSpaceID(), feeds.FeedsQuery{PartialName: name, Take: 10})
			if err != nil {
				return err
			}
			if len(found.Items) > 0 {
				return fmt.Errorf("feed %s still exists", found.Items[0].GetID())
			}
			return nil
		},
		Steps: steps,
	})
}

func feedStringID(resourceType string, id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(resourceType+".test", "id", func(value string) error {
		*id = value
		return nil
	})
}

func feedAction(resourceType string, action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceType+".test", action)}}
}

// feedDocument reads and optionally rewrites the feed as Octopus stores it, without the client's feed types.
func feedDocument(t *testing.T, id string, change func(map[string]any)) map[string]any {
	t.Helper()
	return octopusDocument(t, "feeds/"+id, change)
}

// octopusDocument reads and optionally rewrites a document in the client's space, given its path below the space.
func octopusDocument(t *testing.T, documentPath string, change func(map[string]any)) map[string]any {
	t.Helper()
	spaceID := octoClient.GetSpaceID()
	if spaceID == "" {
		spaceID = "Spaces-1"
	}
	path := fmt.Sprintf("/api/%s/%s", spaceID, documentPath)
	send := func(method string, body io.Reader) map[string]any {
		request, err := http.NewRequest(method, path, body)
		require.NoError(t, err)
		response, err := octoClient.HttpSession().DoRawRequest(request)
		require.NoError(t, err)
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, response.StatusCode, string(content))
		document := map[string]any{}
		require.NoError(t, json.Unmarshal(content, &document))
		return document
	}
	document := send(http.MethodGet, nil)
	if change == nil {
		return document
	}
	change(document)
	body, err := json.Marshal(document)
	require.NoError(t, err)
	return send(http.MethodPut, strings.NewReader(string(body)))
}

// octopusChangesFeedType reports whether Octopus turns a Docker feed into a feed of the given type. Some versions do, and
// 2027.0.13668 refuses it. This tries it with a feed of its own, without the provider.
func octopusChangesFeedType(t *testing.T, feedType feeds.FeedType) bool {
	t.Helper()
	send := func(method string, path string, document map[string]any) (int, string) {
		var body io.Reader
		if document != nil {
			content, err := json.Marshal(document)
			require.NoError(t, err)
			body = strings.NewReader(string(content))
		}
		request, err := http.NewRequest(method, "/api/Spaces-1/feeds"+path, body)
		require.NoError(t, err)
		response, err := octoClient.HttpSession().DoRawRequest(request)
		require.NoError(t, err)
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		return response.StatusCode, string(content)
	}

	status, content := send(http.MethodPost, "", map[string]any{
		"Name": acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), "FeedType": "Docker", "FeedUri": "https://registry.example.com", "ApiVersion": "v2",
	})
	require.Equal(t, http.StatusCreated, status, content)
	feed := map[string]any{}
	require.NoError(t, json.Unmarshal([]byte(content), &feed))
	path := "/" + feed["Id"].(string)
	defer send(http.MethodDelete, path, nil)

	feed["FeedType"] = string(feedType)
	status, content = send(http.MethodPut, path, feed)
	if status == http.StatusBadRequest && strings.Contains(content, "cannot change its type") {
		return false
	}
	require.Equal(t, http.StatusOK, status, content)
	return true
}

// editDeploymentTarget rewrites a deployment target in the client's space after its health checks end. Octopus checks the
// health of every new target in the background. It reads the target, and then writes all of it back with the result, so
// an edit in between is lost. A check can wait minutes for a target that does not answer, so this cancels it.
func editDeploymentTarget(t *testing.T, id string, change func(map[string]any)) {
	t.Helper()
	require.NotEmpty(t, id)
	start := time.Now()
	for {
		checks, running := 0, 0
		for _, item := range octopusDocument(t, "tasks?regarding="+id, nil)["Items"].([]any) {
			task := item.(map[string]any)
			if task["Name"] != "Health" {
				continue
			}
			checks++
			if task["IsCompleted"] == true {
				continue
			}
			running++
			request, err := http.NewRequest(http.MethodPost, fmt.Sprintf("/api/tasks/%s/cancel", task["Id"]), nil)
			require.NoError(t, err)
			// Octopus refuses this when the task ended or is already being cancelled. The next pass reads its state.
			response, err := octoClient.HttpSession().DoRawRequest(request)
			require.NoError(t, err)
			response.Body.Close()
		}
		// The first check appears up to a few seconds after the target. Octopus may be set up not to start one.
		if running == 0 && (checks > 0 || time.Since(start) > 10*time.Second) {
			break
		}
		require.Less(t, time.Since(start), time.Minute, "the health check of %s does not end", id)
		time.Sleep(200 * time.Millisecond)
	}
	octopusDocument(t, "machines/"+id, change)
}

// Every type of feed shares one collection, and a read that asserted the type without checking it crashed the provider.
// This needs no Octopus, and covers each resource against each type.
func TestEveryFeedResourceReportsAnotherFeedType(t *testing.T) {
	feedType := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/feeds/") {
			_, _ = fmt.Fprintf(w, `{"Id":"Feeds-1","Name":"n","SpaceId":"Spaces-1","FeedType":%q,"FeedUri":"https://example.org","AccessKey":"a","Region":"r",
				"Repository":"r","SecretKey":{"HasValue":true},"Password":{"HasValue":false},"UseServiceAccountKey":true,"ServiceAccountJsonKey":{"HasValue":true}}`, feedType)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/feature-toggles") {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = w.Write([]byte(`{"Version":"2099.1.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],
			"Links":{"Self":"/api","Spaces":"/api/spaces{/id}"}}`))
	}))
	defer server.Close()

	config := &Config{Address: server.URL, ApiKey: "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", SpaceID: "Spaces-1"}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())

	// These manage a feed in another way
	exempt := []string{"octopusdeploy_built_in_feed", "octopusdeploy_platform_hub_feed"}
	feedTypes := []string{"BuiltIn", "OctopusProject"}
	for _, fixture := range feedFixtures {
		feedTypes = append(feedTypes, fixture.feedType)
	}

	covered := 0
	for _, newResource := range NewOctopusDeployFrameworkProvider().Resources(context.Background()) {
		var metadata frameworkresource.MetadataResponse
		newResource().Metadata(context.Background(), frameworkresource.MetadataRequest{ProviderTypeName: "octopusdeploy"}, &metadata)
		typeName := metadata.TypeName
		fixture, isFeed := feedFixtures[typeName]
		if !isFeed {
			// a new feed resource has to be added to the list
			isUnlisted := strings.HasSuffix(typeName, "_feed") || strings.HasSuffix(typeName, "_container_registry")
			require.False(t, isUnlisted && !slices.Contains(exempt, typeName), typeName)
			continue
		}
		for _, feedType = range feedTypes {
			covered++
			_, resp := readMissingResource(t, newResource(), config, "Spaces-1")
			// Azure and Google registries were once created as Docker feeds
			legacy := feedType == "Docker" && (fixture.feedType == "AzureContainerRegistry" || fixture.feedType == "GoogleContainerRegistry")
			if feedType == fixture.feedType || legacy {
				require.Empty(t, resp.Diagnostics.Errors(), "%s %s", typeName, feedType)
				continue
			}
			require.True(t, resp.Diagnostics.HasError(), "%s accepted a %s feed", typeName, feedType)
			require.False(t, resp.State.Raw.IsNull(), "%s removed the resource from the state", typeName)
		}
	}
	require.Equal(t, len(feedFixtures)*len(feedTypes), covered)
}

// Issue #282: importing the ID of a feed of another type crashed the provider.
func TestAccImportRefusesAnotherFeedType(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	helm, err := feeds.NewHelmFeed(name + "-helm")
	require.NoError(t, err)
	maven, err := feeds.NewMavenFeed(name + "-maven")
	require.NoError(t, err)
	ids := make([]string, 0, 2)
	for _, feed := range []feeds.IFeed{helm, maven} {
		created, err := feeds.Add(octoClient, feed)
		require.NoError(t, err)
		t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
		ids = append(ids, created.GetID())
	}

	var steps []resource.TestStep
	for resourceType := range feedFixtures {
		id, feedType := ids[0], "Helm"
		if resourceType == "octopusdeploy_helm_feed" {
			id, feedType = ids[1], "Maven"
		}
		steps = append(steps, resource.TestStep{
			Config:        feedFixtureConfig(resourceType, name),
			ResourceName:  resourceType + ".test",
			ImportState:   true,
			ImportStateId: id,
			ExpectError:   regexp.MustCompile(fmt.Sprintf(`feed\s+%s\s+is\s+a\s+%s\s+feed`, id, feedType)),
		})
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

// Issue #282: the client answers a nil feed for a blank name. A create then ended without an error or a state, and an
// update crashed the provider.
func TestAccFeedRefusesABlankName(t *testing.T) {
	t.Parallel()
	forEachFeed(t, func(t *testing.T, resourceType, name string) {
		refused := regexp.MustCompile(`name\s+is\s+(nil\s+or\s+)?empty`)
		feedTest(t, name,
			resource.TestStep{Config: feedFixtureConfig(resourceType, " "), ExpectError: refused},
			resource.TestStep{Config: feedFixtureConfig(resourceType, name)},
			resource.TestStep{Config: feedFixtureConfig(resourceType, " "), ExpectError: refused},
			resource.TestStep{Config: feedFixtureConfig(resourceType, name), ConfigPlanChecks: feedAction(resourceType, plancheck.ResourceActionNoop)},
		)
	})
}

// A value that was removed in Octopus never appeared in a plan.
func TestAccFeedRemovedValueIsPlannedAgain(t *testing.T) {
	t.Parallel()
	forEachFeed(t, func(t *testing.T, resourceType, name string) {
		fixture := feedFixtures[resourceType]
		if fixture.drift == "" {
			t.Skip("has no optional text")
		}
		var id string
		config := feedFixtureConfig(resourceType, name, fixture.drift)
		feedTest(t, name,
			resource.TestStep{Config: config, Check: feedStringID(resourceType, &id)},
			resource.TestStep{
				PreConfig: func() {
					feedDocument(t, id, func(document map[string]any) {
						document[fixture.driftKey] = nil
						if fixture.driftKey == "Username" {
							document["Password"] = map[string]any{"HasValue": false}
						}
					})
				},
				Config:           config,
				ConfigPlanChecks: feedAction(resourceType, plancheck.ResourceActionUpdate),
				Check: func(*terraform.State) error {
					if value := feedDocument(t, id, nil)[fixture.driftKey]; value != "a" {
						return fmt.Errorf("%s is %v", fixture.driftKey, value)
					}
					return nil
				},
			},
		)
	})
}

// Updating an npm or PyPI feed removed its username and password from Octopus.
func TestAccFeedUpdateKeepsTheCredentials(t *testing.T) {
	t.Parallel()
	forEachFeed(t, func(t *testing.T, resourceType, name string) {
		if resourceType == "octopusdeploy_s3_feed" {
			t.Skip("Octopus has no username for an S3 feed")
		}
		var response frameworkresource.SchemaResponse
		for _, newResource := range NewOctopusDeployFrameworkProvider().Resources(context.Background()) {
			var metadata frameworkresource.MetadataResponse
			newResource().Metadata(context.Background(), frameworkresource.MetadataRequest{ProviderTypeName: "octopusdeploy"}, &metadata)
			if metadata.TypeName == resourceType {
				newResource().Schema(context.Background(), frameworkresource.SchemaRequest{}, &response)
			}
		}
		if _, ok := response.Schema.Attributes["username"]; !ok {
			t.Skip("has no username")
		}
		var id string
		check := func(*terraform.State) error {
			document := feedDocument(t, id, nil)
			password, _ := document["Password"].(map[string]any)
			if document["Username"] != "a" || password["HasValue"] != true {
				return fmt.Errorf("Octopus holds username %v and password %v", document["Username"], document["Password"])
			}
			return nil
		}
		credentials := "username = \"a\"\npassword = \"b\""
		feedTest(t, name,
			resource.TestStep{Config: feedFixtureConfig(resourceType, name, credentials), Check: resource.ComposeTestCheckFunc(feedStringID(resourceType, &id), check)},
			resource.TestStep{Config: feedFixtureConfig(resourceType, name+"2", credentials), Check: check},
		)
	})
}

// A feed in another space could not be imported, an import left space_id empty, and changing the space failed.
func TestAccFeedInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	forEachFeed(t, func(t *testing.T, resourceType, name string) {
		inSpace := func(id string) string { return feedFixtureConfig(resourceType, name, fmt.Sprintf("space_id = %q", id)) }
		address := resourceType + ".test"
		importID := func(withSpace bool) resource.ImportStateIdFunc {
			return func(s *terraform.State) (string, error) {
				attributes := s.RootModule().Resources[address].Primary.Attributes
				if withSpace {
					return attributes["space_id"] + ":" + attributes["id"], nil
				}
				return attributes["id"], nil
			}
		}
		secrets := []string{"password", "secret_key", "service_account_json_key"}
		feedTest(t, name,
			resource.TestStep{Config: inSpace(space.ID), Check: resource.TestCheckResourceAttr(address, "space_id", space.ID)},
			resource.TestStep{ResourceName: address, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: secrets, ImportStateIdFunc: importID(true)},
			resource.TestStep{ResourceName: address, ImportState: true, ImportStateId: "Spaces-1:", ExpectError: regexp.MustCompile(`invalid import ID`)},
			resource.TestStep{Config: inSpace(strings.ToLower(space.ID)), ConfigPlanChecks: feedAction(resourceType, plancheck.ResourceActionUpdate)},
			resource.TestStep{
				Config:           inSpace("Spaces-1"),
				ConfigPlanChecks: feedAction(resourceType, plancheck.ResourceActionReplace),
				Check: func(*terraform.State) error {
					remaining, err := feeds.Get(space.Client, space.ID, feeds.FeedsQuery{PartialName: name, Take: 10})
					if err == nil && len(remaining.Items) > 0 {
						err = fmt.Errorf("the feed is still in %s", space.ID)
					}
					return err
				},
			},
			resource.TestStep{ResourceName: address, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: secrets, ImportStateIdFunc: importID(false)},
			resource.TestStep{Config: feedFixtureConfig(resourceType, name), ConfigPlanChecks: feedAction(resourceType, plancheck.ResourceActionNoop)},
		)
	})
}

// An update of a registry that no longer exists crashed the provider, and destroying one failed.
func TestAccFeedDeletedOutsideTerraform(t *testing.T) {
	t.Parallel()
	forEachFeed(t, func(t *testing.T, resourceType, name string) {
		var id string
		remove := func() { require.NoError(t, feeds.DeleteByID(octoClient, octoClient.GetSpaceID(), id)) }
		config := feedFixtureConfig(resourceType, name)
		feedTest(t, name,
			resource.TestStep{Config: config, Check: feedStringID(resourceType, &id)},
			resource.TestStep{PreConfig: remove, Config: config, ConfigPlanChecks: feedAction(resourceType, plancheck.ResourceActionCreate), Check: feedStringID(resourceType, &id)},
			// The feed is gone by the time it is destroyed
			resource.TestStep{Config: config, Check: func(*terraform.State) error { remove(); return nil }, ExpectNonEmptyPlan: true},
		)
	})
}

// Each of these ended the first apply in "Provider produced inconsistent result after apply".
func TestAccFeedKeepsTheConfiguredValue(t *testing.T) {
	t.Parallel()
	credentials := func(username string) string { return fmt.Sprintf("username = %q\npassword = \"b\"", username) }
	registries := []string{"octopusdeploy_docker_container_registry", "octopusdeploy_azure_container_registry", "octopusdeploy_google_container_registry"}
	configs := map[string]string{
		"artifactory trailing slash": "resource \"octopusdeploy_artifactory_generic_feed\" \"test\" {\n name = %q\n repository = \"repo\"\n feed_uri = \"https://example.org/artifactory/\"\n}",
		"padded URI":                 "resource \"octopusdeploy_helm_feed\" \"test\" {\n name = %q\n feed_uri = \" https://example.org \"\n}",
		"padded username":            feedFixtureConfig("octopusdeploy_npm_feed", "%s", credentials(" a ")),
		"padded access key":          "resource \"octopusdeploy_aws_elastic_container_registry\" \"test\" {\n name = %q\n region = \"r\"\n access_key = \" a \"\n secret_key = \"b\"\n}",
		"S3 username":                feedFixtureConfig("octopusdeploy_s3_feed", "%s", credentials("a")),
		"S3 machine credentials":     "resource \"octopusdeploy_s3_feed\" \"test\" {\n name = %q\n use_machine_credentials = true\n access_key = \"a\"\n secret_key = \"b\"\n}",
		"AWS key and OIDC":           feedFixtureConfig("octopusdeploy_aws_elastic_container_registry", "%s", `oidc_authentication = { role_arn = "r" }`),
		"AWS OIDC":                   "resource \"octopusdeploy_aws_elastic_container_registry\" \"test\" {\n name = %q\n region = \"r\"\n oidc_authentication = { role_arn = \"r\" }\n}",
		"Google Cloud Storage OIDC":  "resource \"octopusdeploy_gcs_storage_feed\" \"test\" {\n name = %q\n use_service_account_key = false\n oidc_authentication = { audience = \"a\" }\n}",
		"Google OIDC":                feedFixtureConfig("octopusdeploy_google_container_registry", "%s", `oidc_authentication = { audience = "a" }`),
		"Google empty OIDC":          feedFixtureConfig("octopusdeploy_google_container_registry", "%s", `oidc_authentication = {}`),
		"Azure empty OIDC":           feedFixtureConfig("octopusdeploy_azure_container_registry", "%s", `oidc_authentication = {}`),
	}
	for _, registry := range registries {
		configs["no backoff "+registry] = feedFixtureConfig(registry, "%s", "download_retry_backoff_seconds = 0")
	}
	for label, config := range configs {
		t.Run(label, func(t *testing.T) {
			name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
			// The framework plans again after each step and fails when anything is left to change
			feedTest(t, name, resource.TestStep{Config: fmt.Sprintf(config, name)}, resource.TestStep{Config: fmt.Sprintf(config, name+"2")})
		})
	}
}

// The first of these left a feed in Octopus that Terraform did not know about, and the second never applied.
func TestAccFeedRefusesCredentialsThatCannotWork(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feedTest(t, name,
		resource.TestStep{
			Config:      fmt.Sprintf("resource \"octopusdeploy_aws_elastic_container_registry\" \"test\" {\n name = %q\n region = \"r\"\n access_key = \"a\"\n}", name),
			ExpectError: regexp.MustCompile(`secret_key\s+is\s+required`),
		},
		resource.TestStep{
			Config:      feedFixtureConfig("octopusdeploy_google_container_registry", name, "username = \"a\"\npassword = \"b\"\noidc_authentication = { audience = \"a\" }"),
			ExpectError: regexp.MustCompile(`Invalid\s+Attribute\s+Combination`),
		},
		resource.TestStep{Config: "# an invalid configuration must not be the last one"},
	)
}

// Octopus clears the API version when the URI changes, and stores the one it detects when none is configured.
func TestAccContainerRegistryAPIVersion(t *testing.T) {
	t.Parallel()
	for _, resourceType := range []string{"octopusdeploy_docker_container_registry", "octopusdeploy_azure_container_registry", "octopusdeploy_google_container_registry"} {
		t.Run(strings.TrimPrefix(resourceType, "octopusdeploy_"), func(t *testing.T) {
			name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
			var id string
			config := func(uri, version string) string {
				return fmt.Sprintf("resource %q \"test\" {\n name = %q\n feed_uri = %q\n %s\n}", resourceType, name, uri, version)
			}
			holds := func(expected any) resource.TestCheckFunc {
				return func(*terraform.State) error {
					if version := feedDocument(t, id, nil)["ApiVersion"]; version != expected && !(version == nil && expected == "") {
						return fmt.Errorf("Octopus holds API version %v, not %v", version, expected)
					}
					return nil
				}
			}
			feedTest(t, name,
				resource.TestStep{Config: config("https://one.example.org", `api_version = "v2"`), Check: resource.ComposeTestCheckFunc(feedStringID(resourceType, &id), holds("v2"))},
				resource.TestStep{Config: config(" https://two.example.org ", `api_version = "v2"`), Check: holds("v2")},
				resource.TestStep{Config: config("https://two.example.org", ""), Check: holds("")},
				resource.TestStep{
					PreConfig: func() {
						feedDocument(t, id, func(document map[string]any) { document["ApiVersion"] = "v2" })
					},
					Config:           config("https://two.example.org", ""),
					ConfigPlanChecks: feedAction(resourceType, plancheck.ResourceActionNoop),
				},
			)
		})
	}
}
