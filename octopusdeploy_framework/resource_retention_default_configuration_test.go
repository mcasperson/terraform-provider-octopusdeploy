package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// retentionDefaultConfigurationHeld holds what the instance reported before the
// tests of this resource wrote to it. The instance has one retention default
// configuration and every space shares it, so these tests put it back the way
// they found it, which they can do because Octopus reports the one setting the
// configuration holds.
//
// What the instance held is captured once for a run of these tests rather than
// once per test, so every test puts the instance back as it was when the run
// began, which is what keeping the capture means a test of these tests cannot
// leave the instance holding a default of its own.
var retentionDefaultConfigurationHeld *retentionDefaultConfiguration

// The instance holds one retention default configuration, so these tests write
// it, change it and put it back at the end of each one. The day counts named
// here are long enough that no release of the instance falls inside the retention
// the configuration names while the tests run.
func TestAccRetentionDefaultConfiguration(t *testing.T) {
	resourceName := "octopusdeploy_retention_default_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckRetentionDefaultConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotRetentionDefaultConfiguration,
				Config:    testAccRetentionDefaultConfigurationConfig(3650),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationDays(3650),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.RetentionDefaultConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "3650"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.RetentionDefaultConfigurationID,
				ImportStateVerify: true,
			},
			// The default can be changed, and Octopus replaces the whole
			// configuration with every write, so the change lands on its own.
			{
				Config: testAccRetentionDefaultConfigurationConfig(730),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationDays(730),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "730"),
				),
			},
		},
	})
}

// Octopus replaces the whole configuration with every request it accepts, and
// this configuration holds one setting, so a configuration that stops naming the
// default it wrote leaves the instance holding no default at all rather than the
// one it was written.
func TestAccRetentionDefaultConfigurationClearsTheDefault(t *testing.T) {
	resourceName := "octopusdeploy_retention_default_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckRetentionDefaultConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotRetentionDefaultConfiguration,
				Config:    testAccRetentionDefaultConfigurationConfig(730),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationDays(730),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "730"),
				),
			},
			{
				Config: testAccRetentionDefaultConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationHoldingNoDefault(),
					resource.TestCheckNoResourceAttr(resourceName, "retention_days"),
				),
			},
			// A default named again replaces the absence of one the same way it
			// replaces another default.
			{
				Config: testAccRetentionDefaultConfigurationConfig(1460),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationDays(1460),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "1460"),
				),
			},
		},
	})
}

// A default changed on the instance behind Terraform's back is read back and
// corrected, because the configuration of the instance is what this resource
// reads rather than anything it remembers of its last write.
func TestAccRetentionDefaultConfigurationCorrectsAChangeMadeOutsideTerraform(t *testing.T) {
	resourceName := "octopusdeploy_retention_default_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckRetentionDefaultConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotRetentionDefaultConfiguration,
				Config:    testAccRetentionDefaultConfigurationConfig(730),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationDays(730),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "730"),
				),
			},
			{
				PreConfig: testAccSetRetentionDefaultConfiguration(1460),
				Config:    testAccRetentionDefaultConfigurationConfig(730),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckRetentionDefaultConfigurationDays(730),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "730"),
				),
			},
		},
	})
}

// Octopus refuses a negative count of days, and the provider refuses one before
// asking, which leaves the configuration of the instance alone.
func TestAccRetentionDefaultConfigurationRefusesANegativeNumberOfDays(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckRetentionDefaultConfigurationLeftAlone,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotRetentionDefaultConfiguration,
				Config:      testAccRetentionDefaultConfigurationConfig(-1),
				ExpectError: regexp.MustCompile(`(?i)retention_days\s+value\s+must\s+be\s+between\s+0\s+and\s+2147483647`),
			},
		},
	})
}

func TestRetentionDefaultConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/configuration/retention-default", retentionDefaultConfigurationPath())
}

func TestRetentionDefaultConfigurationRequest(t *testing.T) {
	// A configuration naming a default writes the days it names, and one naming
	// nothing writes no days at all, which is how Octopus is told to hold none:
	// the configuration it stores is replaced whole with every request.
	days := retentionDefaultConfigurationRequest(&schemas.RetentionDefaultConfigurationResourceModel{
		RetentionDays: types.Int64Value(730),
	})

	require.NotNil(t, days.RetentionDays)
	require.Equal(t, int64(730), *days.RetentionDays)

	none := retentionDefaultConfigurationRequest(&schemas.RetentionDefaultConfigurationResourceModel{
		RetentionDays: types.Int64Null(),
	})

	require.Nil(t, none.RetentionDays)

	unknown := retentionDefaultConfigurationRequest(&schemas.RetentionDefaultConfigurationResourceModel{
		RetentionDays: types.Int64Unknown(),
	})

	require.Nil(t, unknown.RetentionDays)
}

func TestFlattenRetentionDefaultConfiguration(t *testing.T) {
	held := int64(730)

	model := schemas.RetentionDefaultConfigurationResourceModel{}

	flattenRetentionDefaultConfiguration(&retentionDefaultConfiguration{
		ID:            schemas.RetentionDefaultConfigurationID,
		RetentionDays: &held,
	}, &model)

	require.Equal(t, schemas.RetentionDefaultConfigurationID, model.ID.ValueString())
	require.Equal(t, int64(730), model.RetentionDays.ValueInt64())

	// An instance holding no default is reported as null rather than as zero days.
	empty := schemas.RetentionDefaultConfigurationResourceModel{}

	flattenRetentionDefaultConfiguration(&retentionDefaultConfiguration{
		ID: schemas.RetentionDefaultConfigurationID,
	}, &empty)

	require.Equal(t, schemas.RetentionDefaultConfigurationID, empty.ID.ValueString())
	require.True(t, empty.RetentionDays.IsNull())
}

func TestFlattenRetentionDefaultConfigurationDataSource(t *testing.T) {
	held := int64(1460)

	data := flattenRetentionDefaultConfigurationDataSource(&retentionDefaultConfiguration{
		ID:            schemas.RetentionDefaultConfigurationID,
		RetentionDays: &held,
	})

	require.Equal(t, schemas.RetentionDefaultConfigurationID, data.ID.ValueString())
	require.Equal(t, int64(1460), data.RetentionDays.ValueInt64())

	alone := flattenRetentionDefaultConfigurationDataSource(&retentionDefaultConfiguration{
		ID: schemas.RetentionDefaultConfigurationID,
	})

	require.Equal(t, schemas.RetentionDefaultConfigurationID, alone.ID.ValueString())
	require.True(t, alone.RetentionDays.IsNull())
}

// testAccSnapshotRetentionDefaultConfiguration remembers what the instance holds
// before a test writes to it, because the instance holds one retention default
// configuration for every space it has.
//
// What the instance held is captured once per test. The harness asks for the
// pre-config of a step more than once - once for the apply and again for the plan
// it checks afterwards - and a second capture would remember the value the test
// itself had just written, which is not the state the instance was found in and
// would leave that value behind when the test ended.
func testAccSnapshotRetentionDefaultConfiguration() {
	if retentionDefaultConfigurationHeld != nil {
		return
	}

	if octoClient == nil {
		return
	}

	configuration, err := getRetentionDefaultConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the retention default configuration before changing it: %s", err))
	}

	retentionDefaultConfigurationHeld = configuration
}

// testAccSetRetentionDefaultConfiguration writes a default to the instance before
// a test begins, which is how a default set outside this resource - in the web
// interface, or by another tool - is put in front of it. The capture of what the
// instance held is guarded, so asking for this pre-config twice leaves the same
// default written rather than capturing what the first asking had already
// written.
func testAccSetRetentionDefaultConfiguration(retentionDays int64) func() {
	return func() {
		testAccSnapshotRetentionDefaultConfiguration()

		if octoClient == nil {
			return
		}

		days := retentionDays
		if err := modifyRetentionDefaultConfiguration(octoClient, &retentionDefaultConfiguration{RetentionDays: &days}); err != nil {
			panic(fmt.Sprintf("unable to set the retention default configuration before the test: %s", err))
		}
	}
}

// testAccCheckRetentionDefaultConfigurationRestored puts the retention default
// configuration of the instance back as it was found, and fails when that did not
// take.
func testAccCheckRetentionDefaultConfigurationRestored(_ *terraform.State) error {
	if retentionDefaultConfigurationHeld == nil {
		return fmt.Errorf("the retention default configuration of the instance was never captured, so it cannot be restored")
	}

	if err := modifyRetentionDefaultConfiguration(octoClient, &retentionDefaultConfiguration{
		RetentionDays: retentionDefaultConfigurationHeld.RetentionDays,
	}); err != nil {
		return fmt.Errorf("error restoring the retention default configuration: %s", err)
	}

	configuration, err := getRetentionDefaultConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving retention default configuration: %s", err)
	}

	if diff := retentionDefaultConfigurationDifference(retentionDefaultConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the retention default configuration was not restored: %s", diff)
	}

	return nil
}

// testAccCheckRetentionDefaultConfigurationLeftAlone asks the instance at the end
// of a test whether it still holds what it held before the test began, which is
// what a test refused before it wrote anything leaves behind.
func testAccCheckRetentionDefaultConfigurationLeftAlone(_ *terraform.State) error {
	if retentionDefaultConfigurationHeld == nil {
		return fmt.Errorf("the retention default configuration of the instance was never captured, so it cannot be compared")
	}

	configuration, err := getRetentionDefaultConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving retention default configuration: %s", err)
	}

	if diff := retentionDefaultConfigurationDifference(retentionDefaultConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the retention default configuration should have been left alone: %s", diff)
	}

	return nil
}

// retentionDefaultConfigurationDifference names the properties of two
// configurations that an instance does not report the same way.
func retentionDefaultConfigurationDifference(expected *retentionDefaultConfiguration, actual *retentionDefaultConfiguration) string {
	difference := ""

	if (expected.RetentionDays == nil) != (actual.RetentionDays == nil) {
		difference += fmt.Sprintf(" RetentionDays should be %s but is %s,", retentionDefaultConfigurationDaysAsReported(expected), retentionDefaultConfigurationDaysAsReported(actual))
	} else if expected.RetentionDays != nil && *expected.RetentionDays != *actual.RetentionDays {
		difference += fmt.Sprintf(" RetentionDays should be %s but is %s,", retentionDefaultConfigurationDaysAsReported(expected), retentionDefaultConfigurationDaysAsReported(actual))
	}

	return difference
}

// retentionDefaultConfigurationDaysAsReported names the default a configuration
// holds, including the absence of one, which is a state of its own rather than a
// count of zero.
func retentionDefaultConfigurationDaysAsReported(configuration *retentionDefaultConfiguration) string {
	if configuration.RetentionDays == nil {
		return "no default"
	}

	return fmt.Sprintf("%d days", *configuration.RetentionDays)
}

// testAccCheckRetentionDefaultConfigurationDays asks the instance how many days it
// keeps the things it retires for anything naming no retention policy of its own.
func testAccCheckRetentionDefaultConfigurationDays(retentionDays int64) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getRetentionDefaultConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving retention default configuration: %s", err)
		}

		if configuration.RetentionDays == nil {
			return fmt.Errorf("the retention default configuration should hold %d days, but holds no default", retentionDays)
		}

		if *configuration.RetentionDays != retentionDays {
			return fmt.Errorf("the retention default configuration should hold %d days, but holds %d", retentionDays, *configuration.RetentionDays)
		}

		return nil
	}
}

// testAccCheckRetentionDefaultConfigurationHoldingNoDefault asks the instance
// whether it holds no default at all, which is what a configuration naming none
// leaves behind, and is not the same as a default of zero days.
func testAccCheckRetentionDefaultConfigurationHoldingNoDefault() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getRetentionDefaultConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving retention default configuration: %s", err)
		}

		if configuration.RetentionDays != nil {
			return fmt.Errorf("the retention default configuration should hold no default, but holds %d days", *configuration.RetentionDays)
		}

		return nil
	}
}

func testAccRetentionDefaultConfigurationConfig(retentionDays int64) string {
	return fmt.Sprintf(`
resource "octopusdeploy_retention_default_configuration" "acceptance" {
  retention_days = %d
}
`, retentionDays)
}

// testAccRetentionDefaultConfigurationEmptyConfig names no default at all, which
// is the whole of what Octopus is asked to hold: no default.
func testAccRetentionDefaultConfigurationEmptyConfig() string {
	return `
resource "octopusdeploy_retention_default_configuration" "acceptance" {}
`
}
