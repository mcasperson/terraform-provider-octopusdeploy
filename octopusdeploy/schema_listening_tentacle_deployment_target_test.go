package octopusdeploy

import (
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The data source must accept every target it flattens. Before flattenListeningTentacleDeploymentTarget
// dropped the endpoint key, Set failed on it and the data source returned a null list.
func TestListeningTentacleDeploymentTargetDataSourceAcceptsFlattenedTarget(t *testing.T) {
	uri, err := url.Parse("https://tentacle.example.com:10933/")
	if err != nil {
		t.Fatal(err)
	}

	target := machines.NewDeploymentTarget(
		"Listening Tentacle Unit Test",
		machines.NewListeningTentacleEndpoint(uri, "00112233445566778899AABBCCDDEEFF00112233"),
		[]string{"Environments-1"},
		[]string{"Development Team"},
	)
	target.ID = "Machines-1"

	flattened := flattenListeningTentacleDeploymentTarget(target)
	if _, ok := flattened["endpoint"]; ok {
		t.Fatal("the flattened target must not carry an endpoint key, because the data source schema does not declare one")
	}

	d := schema.TestResourceDataRaw(t, dataSourceListeningTentacleDeploymentTargets().Schema, map[string]interface{}{})
	if err := d.Set("listening_tentacle_deployment_targets", []interface{}{flattened}); err != nil {
		t.Fatalf("setting the flattened target failed: %v", err)
	}

	targets := d.Get("listening_tentacle_deployment_targets").([]interface{})
	if len(targets) != 1 {
		t.Fatalf("expected one target, got %d", len(targets))
	}

	if got := targets[0].(map[string]interface{})["tentacle_url"]; got != uri.String() {
		t.Fatalf("expected tentacle_url %q, got %q", uri.String(), got)
	}
}
