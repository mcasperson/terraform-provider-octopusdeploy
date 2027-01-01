package octopusdeploy

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccKubernetesClusterDeploymentTargetBasic(t *testing.T) {
	t.Parallel()
	accountLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountUsername := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	userRoleLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	userRoleName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	clusterURL := "https://example.com"
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	newClusterURL := "http://www.example.com"

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testDeploymentTargetCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccKubernetesClusterDeploymentTargetBasic(accountLocalName, accountName, accountUsername, environmentLocalName, environmentName, userRoleLocalName, userRoleName, localName, name, clusterURL),
			},
			{
				Config: testAccKubernetesClusterDeploymentTargetBasic(accountLocalName, accountName, accountUsername, environmentLocalName, environmentName, userRoleLocalName, userRoleName, localName, name, newClusterURL),
			},
		},
	})
}

func TestAccKubernetesClusterDeploymentTargetAws(t *testing.T) {
	t.Parallel()
	accountLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountAccessKey := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountSecretKey := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	userRoleLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	userRoleName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	clusterName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	clusterURL := "https://example.com"
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testDeploymentTargetCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccKubernetesClusterDeploymentTargetAws(
					accountLocalName,
					accountName,
					accountAccessKey,
					accountSecretKey,
					environmentLocalName,
					environmentName,
					userRoleLocalName,
					userRoleName,
					localName,
					name,
					clusterURL,
					clusterName),
			},
		},
	})
}

func TestAccKubernetesClusterDeploymentTargetGcp(t *testing.T) {
	t.Parallel()
	accountLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	accountUsername := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environmentName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	userRoleLocalName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	userRoleName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	clusterName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	clusterURL := "https://example.com"
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	project := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	region := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testDeploymentTargetCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccKubernetesClusterDeploymentTargetGcp(
					accountLocalName,
					accountName,
					accountUsername,
					environmentLocalName,
					environmentName,
					userRoleLocalName,
					userRoleName,
					localName,
					name,
					clusterURL,
					clusterName,
					project,
					region),
			},
		},
	})
}

func testAccKubernetesClusterDeploymentTargetBasic(accountLocalName string, accountName string, accountUsername string, environmentLocalName string, environmentName string, userRoleLocalName string, userRoleName string, localName string, name string, clusterURL string) string {
	allowDynamicInfrastructure := false
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	sortOrder := acctest.RandIntRange(1, 10)
	useGuidedFailure := false

	usernamePasswordAccountID := "${octopusdeploy_username_password_account." + accountLocalName + ".id}"
	environmentID := "${octopusdeploy_environment." + environmentLocalName + ".id}"
	userRoleID := "${octopusdeploy_user_role." + userRoleLocalName + ".id}"

	return fmt.Sprintf(testUsernamePasswordMinimum(accountLocalName, accountName, accountUsername)+"\n"+
		testAccEnvironment(environmentLocalName, environmentName, description, allowDynamicInfrastructure, sortOrder, useGuidedFailure)+"\n"+
		testUserRoleMinimum(userRoleLocalName, userRoleName)+"\n"+
		`resource "octopusdeploy_kubernetes_cluster_deployment_target" "%s" {
		   cluster_url  = "%s"
		   environments = ["%s"]
		   name         = "%s"
		   roles        = ["%s"]
		   tenanted_deployment_participation = "Untenanted"

		   authentication {
		     account_id = "%s"
		   }
	     }`, localName, clusterURL, environmentID, name, userRoleID, usernamePasswordAccountID)
}

func testUsernamePasswordMinimum(localName string, name string, username string) string {
	return fmt.Sprintf(`resource "octopusdeploy_username_password_account" "%s" {
		name     = "%s"
		username = "%s"
	}`, localName, name, username)
}

func testAccKubernetesClusterDeploymentTargetGcp(
	accountLocalName string,
	accountName string,
	accountJSONKey string,
	environmentLocalName string,
	environmentName string,
	userRoleLocalName string,
	userRoleName string,
	localName string,
	name string,
	clusterURL string,
	clusterName string,
	project string,
	region string) string {
	gcpAccountID := "${octopusdeploy_gcp_account." + accountLocalName + ".id}"
	environmentID := "${octopusdeploy_environment." + environmentLocalName + ".id}"
	userRoleID := "${octopusdeploy_user_role." + userRoleLocalName + ".id}"

	allowDynamicInfrastructure := false
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	sortOrder := acctest.RandIntRange(1, 10)
	useGuidedFailure := false

	return fmt.Sprintf(testGcpAccount(accountLocalName, accountName, accountJSONKey)+"\n"+
		testAccEnvironment(environmentLocalName, environmentName, description, allowDynamicInfrastructure, sortOrder, useGuidedFailure)+"\n"+
		testUserRoleMinimum(userRoleLocalName, userRoleName)+"\n"+
		`resource "octopusdeploy_kubernetes_cluster_deployment_target" "%s" {
		   cluster_url  = "%s"
		   environments = ["%s"]
		   name         = "%s"
		   roles        = ["%s"]
		   tenanted_deployment_participation = "Untenanted"

		   gcp_account_authentication {
		     account_id = "%s"
			 cluster_name = "%s"
			 project = "%s"
			 region = "%s"
		   }
	     }`, localName, clusterURL, environmentID, name, userRoleID, gcpAccountID, clusterName, project, region)
}

func testAccKubernetesClusterDeploymentTargetAws(
	accountLocalName string,
	accountName string,
	accountAccessKey string,
	accountSecretKey string,
	environmentLocalName string,
	environmentName string,
	userRoleLocalName string,
	userRoleName string,
	localName string,
	name string,
	clusterURL string,
	clusterName string) string {
	awsAccountID := "${octopusdeploy_aws_account." + accountLocalName + ".id}"
	environmentID := "${octopusdeploy_environment." + environmentLocalName + ".id}"
	userRoleID := "${octopusdeploy_user_role." + userRoleLocalName + ".id}"

	allowDynamicInfrastructure := false
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	sortOrder := acctest.RandIntRange(1, 10)
	useGuidedFailure := false

	return fmt.Sprintf(testAwsAccount(accountLocalName, accountName, accountAccessKey, accountSecretKey)+"\n"+
		testAccEnvironment(environmentLocalName, environmentName, description, allowDynamicInfrastructure, sortOrder, useGuidedFailure)+"\n"+
		testUserRoleMinimum(userRoleLocalName, userRoleName)+"\n"+
		`resource "octopusdeploy_kubernetes_cluster_deployment_target" "%s" {
		   cluster_url  = "%s"
		   environments = ["%s"]
		   name         = "%s"
		   roles        = ["%s"]
		   tenanted_deployment_participation = "Untenanted"

		   aws_account_authentication {
		     account_id = "%s"
			 cluster_name = "%s"
		   }
	     }`, localName, clusterURL, environmentID, name, userRoleID, awsAccountID, clusterName)
}

// testAccKubernetesClusterTargetCheckDestroy checks the kind this resource manages; the
// shared testDeploymentTargetCheckDestroy only looks at octopusdeploy_deployment_target.
func testAccKubernetesClusterTargetCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "octopusdeploy_kubernetes_cluster_deployment_target" {
			continue
		}

		if _, err := octoClient.Machines.GetByID(rs.Primary.ID); err == nil {
			return fmt.Errorf("deployment target (%s) still exists", rs.Primary.ID)
		}
	}

	return nil
}

// testAccKubernetesClusterTargetFixtures returns the username-password account and the
// environments that the Kubernetes cluster target tests share, named after a suffix so
// that concurrent runs do not collide.
func testAccKubernetesClusterTargetFixtures(suffix, accountName string, environmentNames ...string) (string, []string) {
	accountLocalName := "k8sct_account_" + suffix
	accountUsername := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	description := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)

	config := testUsernamePasswordMinimum(accountLocalName, accountName, accountUsername)
	environmentLocalNames := make([]string, 0, len(environmentNames))
	for i, environmentName := range environmentNames {
		environmentLocalName := fmt.Sprintf("k8sct_env%d_%s", i, suffix)
		environmentLocalNames = append(environmentLocalNames, environmentLocalName)
		config += "\n" + testAccEnvironment(environmentLocalName, environmentName, description, false, i+1, false)
	}
	return config, environmentLocalNames
}

// An imported target reads back the same values the configuration wrote. The health
// fields are answered by a health check that runs against a cluster that does not exist,
// so status_summary carries a timestamp that moves, health_status is not stable, and
// has_latest_calamari is answered differently by the create and by a later read.
func TestAccKubernetesClusterDeploymentTargetImport(t *testing.T) {
	t.Parallel()
	suffix := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	name := "k8sct-import-" + suffix
	accountName := "k8sct-account-" + suffix
	clusterURL := "https://import.example.com"

	config, environmentLocalNames := testAccKubernetesClusterTargetFixtures(suffix, accountName, "k8sct-env-"+suffix)
	localName := "k8sct_target_" + suffix
	resourceName := "octopusdeploy_kubernetes_cluster_deployment_target." + localName

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccKubernetesClusterTargetCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config + "\n" + fmt.Sprintf(`
resource "octopusdeploy_kubernetes_cluster_deployment_target" "%s" {
  cluster_url                     = "%s"
  environments                    = ["${octopusdeploy_environment.%s.id}"]
  name                            = "%s"
  namespace                       = "production"
  roles                           = ["web"]
  tenanted_deployment_participation = "Untenanted"

  authentication {
    account_id = "${octopusdeploy_username_password_account.k8sct_account_%s.id}"
  }
}`, localName, clusterURL, environmentLocalNames[0], name, suffix),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"has_latest_calamari", "health_status", "status", "status_summary"},
			},
		},
	})
}

// Octopus trims the cluster URL and the namespace, sorts the roles and the environment
// ids, and answers them in an order of its own. A configuration that writes white space
// around the text and the lists in another order must still converge to an empty plan.
func TestAccKubernetesClusterDeploymentTargetPaddedValuesConverge(t *testing.T) {
	t.Parallel()
	suffix := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	name := "k8sct-pad-" + suffix
	accountName := "k8sct-account-" + suffix
	clusterURL := "  https://pad.example.com  "

	config, environmentLocalNames := testAccKubernetesClusterTargetFixtures(suffix, accountName, "k8sct-env-a-"+suffix, "k8sct-env-b-"+suffix)
	localName := "k8sct_target_" + suffix

	roleA := "k8sct-zeta-" + suffix
	roleB := "k8sct-alpha-" + suffix

	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccKubernetesClusterTargetCheckDestroy,
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config + "\n" + fmt.Sprintf(`
resource "octopusdeploy_kubernetes_cluster_deployment_target" "%s" {
  cluster_url                     = "%s"
  environments                    = ["${octopusdeploy_environment.%s.id}", "${octopusdeploy_environment.%s.id}"]
  name                            = "%s"
  namespace                       = "  production  "
  roles                           = ["%s", "%s"]
  tenanted_deployment_participation = "Untenanted"

  authentication {
    account_id = "${octopusdeploy_username_password_account.k8sct_account_%s.id}"
  }
}`, localName, clusterURL, environmentLocalNames[1], environmentLocalNames[0], name, roleB, roleA, suffix),
			},
		},
	})
}

// A cluster URL that carries credentials would be stored and answered back verbatim,
// putting the secret into the state for no reason, so the provider refuses it while
// planning.
func TestAccKubernetesClusterDeploymentTargetRefusesCredentialsInClusterURL(t *testing.T) {
	t.Parallel()
	suffix := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	localName := "k8sct_target_" + suffix

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_kubernetes_cluster_deployment_target" "%s" {
  cluster_url                     = "https://user:pass@example.com"
  environments                    = ["Environments-1"]
  name                            = "k8sct-cred-%s"
  roles                           = ["web"]
  tenanted_deployment_participation = "Untenanted"

  authentication {
    account_id = "Accounts-1"
  }
}`, localName, suffix),
				ExpectError: regexp.MustCompile(`must not carry credentials`),
			},
		},
	})
}

// Octopus refuses a namespace that is not a lowercase RFC 1123 label, so the provider
// refuses it while planning with the same message.
func TestAccKubernetesClusterDeploymentTargetRefusesInvalidNamespace(t *testing.T) {
	t.Parallel()
	suffix := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	localName := "k8sct_target_" + suffix

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_kubernetes_cluster_deployment_target" "%s" {
  cluster_url                     = "https://namespace.example.com"
  environments                    = ["Environments-1"]
  name                            = "k8sct-ns-%s"
  namespace                       = "Invalid_Namespace"
  roles                           = ["web"]
  tenanted_deployment_participation = "Untenanted"

  authentication {
    account_id = "Accounts-1"
  }
}`, localName, suffix),
				ExpectError: regexp.MustCompile(`lower case alphanumeric`),
			},
		},
	})
}
