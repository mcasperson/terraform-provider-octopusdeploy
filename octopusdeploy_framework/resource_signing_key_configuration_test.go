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

// signingKeyConfigurationHeld holds what the instance reported before the tests
// of this resource wrote to it. The instance has one signing key configuration
// and every space shares it, so these tests put it back the way they found it,
// which they can do for every property of it because Octopus reports them all.
var signingKeyConfigurationHeld *signingKeyConfiguration

// The instance holds one signing key configuration, so these tests write it,
// change it and put it back at the end of each one.
func TestAccSigningKeyConfiguration(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resourceName := "octopusdeploy_signing_key_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config:    testAccSigningKeyConfigurationConfig(30, 45, "Internal"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(30, 45),
					testAccCheckSigningKeyConfigurationHostingLocation("Internal"),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.SigningKeyConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "expire_after_days", "30"),
					resource.TestCheckResourceAttr(resourceName, "revoke_after_days", "45"),
					resource.TestCheckResourceAttr(resourceName, "public_key_hosting_location", "Internal"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds.
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateId:     schemas.SigningKeyConfigurationID,
				ImportStateVerify: true,
			},
			// Every attribute of the configuration can be changed, and
			// Octopus replaces the whole of it with each write, so the
			// attributes a change leaves as they are keep their values.
			{
				Config: testAccSigningKeyConfigurationConfig(120, 60, "External"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(120, 60),
					testAccCheckSigningKeyConfigurationHostingLocation("External"),
					resource.TestCheckResourceAttr(resourceName, "expire_after_days", "120"),
					resource.TestCheckResourceAttr(resourceName, "revoke_after_days", "60"),
					resource.TestCheckResourceAttr(resourceName, "public_key_hosting_location", "External"),
				),
			},
		},
	})
}

// A configuration of this type names no attributes at all and is still written
// a whole configuration, because Octopus requires both day counts with every
// request and reads a request naming no hosting location as the internal one, so
// what such a configuration holds is what the instance already held.
func TestAccSigningKeyConfigurationKeepsWhatTheInstanceHolds(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resourceName := "octopusdeploy_signing_key_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotSigningKeyConfiguration,
				Config:    testAccSigningKeyConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationUnchanged(),
					resource.TestCheckResourceAttrWith(resourceName, "expire_after_days", func(value string) error {
						return testAccCompareSigningKeyConfigurationInt("expire_after_days", signingKeyConfigurationHeld.ExpireAfterDays, value)
					}),
					resource.TestCheckResourceAttrWith(resourceName, "revoke_after_days", func(value string) error {
						return testAccCompareSigningKeyConfigurationInt("revoke_after_days", signingKeyConfigurationHeld.RevokeAfterDays, value)
					}),
					resource.TestCheckResourceAttrWith(resourceName, "public_key_hosting_location", func(value string) error {
						if value != signingKeyConfigurationHeld.PublicKeyHostingLocation {
							return fmt.Errorf("the state should hold the hosting location the instance held, %q, but holds %q", signingKeyConfigurationHeld.PublicKeyHostingLocation, value)
						}

						return nil
					}),
				),
			},
			// A configuration that stops naming what it wrote keeps what
			// it wrote rather than settling on a value or a location of
			// the provider's own.
			{
				Config: testAccSigningKeyConfigurationConfig(schemas.SigningKeyConfigurationMinimumDays, schemas.SigningKeyConfigurationMaximumDays, "External"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(schemas.SigningKeyConfigurationMinimumDays, schemas.SigningKeyConfigurationMaximumDays),
					testAccCheckSigningKeyConfigurationHostingLocation("External"),
				),
			},
			{
				Config: testAccSigningKeyConfigurationEmptyConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSigningKeyConfigurationDays(schemas.SigningKeyConfigurationMinimumDays, schemas.SigningKeyConfigurationMaximumDays),
					testAccCheckSigningKeyConfigurationHostingLocation("External"),
					resource.TestCheckResourceAttr(resourceName, "expire_after_days", fmt.Sprintf("%d", schemas.SigningKeyConfigurationMinimumDays)),
					resource.TestCheckResourceAttr(resourceName, "revoke_after_days", fmt.Sprintf("%d", schemas.SigningKeyConfigurationMaximumDays)),
					resource.TestCheckResourceAttr(resourceName, "public_key_hosting_location", "External"),
				),
			},
		},
	})
}

// Octopus accepts a day count only between one and three hundred and sixty
// five, and the provider refuses one outside that span before asking, which
// leaves the configuration of the instance alone.
func TestAccSigningKeyConfigurationRefusesADayCountOutOfItsSpan(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotSigningKeyConfiguration,
				Config:      testAccSigningKeyConfigurationConfig(366, 90, "Internal"),
				ExpectError: regexp.MustCompile(`(?i)expire_after_days\s+value\s+must\s+be\s+between\s+1\s+and\s+365`),
			},
			{
				Config:      testAccSigningKeyConfigurationConfig(90, 0, "Internal"),
				ExpectError: regexp.MustCompile(`(?i)revoke_after_days\s+value\s+must\s+be\s+between\s+1\s+and\s+365`),
			},
		},
	})
}

// Octopus knows two hosting locations and refuses any other, so the provider
// names the two it accepts rather than sending one it would answer with.
func TestAccSigningKeyConfigurationRefusesAnUnknownHostingLocation(t *testing.T) {
	parallelExclusive(t, "signing_key_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSigningKeyConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotSigningKeyConfiguration,
				Config:      testAccSigningKeyConfigurationConfig(90, 90, "Everywhere"),
				ExpectError: regexp.MustCompile(`(?i)public_key_hosting_location\s+value\s+must\s+be\s+one\s+of`),
			},
		},
	})
}

func TestSigningKeyConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/signingkeyconfiguration", signingKeyConfigurationPath())
}

func TestSigningKeyConfigurationRequest(t *testing.T) {
	// A configuration names everything Octopus asks for with every request,
	// because Octopus replaces the whole of the configuration it holds.
	request := signingKeyConfigurationRequest(&schemas.SigningKeyConfigurationResourceModel{
		ExpireAfterDays:          types.Int64Value(30),
		RevokeAfterDays:          types.Int64Value(45),
		PublicKeyHostingLocation: types.StringValue("External"),
	})

	require.Equal(t, 30, request.ExpireAfterDays)
	require.Equal(t, 45, request.RevokeAfterDays)
	require.Equal(t, "External", request.PublicKeyHostingLocation)
}

func TestFlattenSigningKeyConfiguration(t *testing.T) {
	model := schemas.SigningKeyConfigurationResourceModel{}

	flattenSigningKeyConfiguration(&signingKeyConfiguration{
		ExpireAfterDays:          120,
		RevokeAfterDays:          60,
		PublicKeyHostingLocation: "External",
	}, &model)

	require.Equal(t, schemas.SigningKeyConfigurationID, model.ID.ValueString())
	require.Equal(t, int64(120), model.ExpireAfterDays.ValueInt64())
	require.Equal(t, int64(60), model.RevokeAfterDays.ValueInt64())
	require.Equal(t, "External", model.PublicKeyHostingLocation.ValueString())
}

func TestFlattenSigningKeyConfigurationDataSource(t *testing.T) {
	data := flattenSigningKeyConfigurationDataSource(&signingKeyConfiguration{
		ExpireAfterDays:          90,
		RevokeAfterDays:          90,
		PublicKeyHostingLocation: "Internal",
	})

	require.Equal(t, schemas.SigningKeyConfigurationID, data.ID.ValueString())
	require.Equal(t, int64(90), data.ExpireAfterDays.ValueInt64())
	require.Equal(t, int64(90), data.RevokeAfterDays.ValueInt64())
	require.Equal(t, "Internal", data.PublicKeyHostingLocation.ValueString())
}

// testAccSnapshotSigningKeyConfiguration remembers what the instance holds
// before a test writes to it, because the instance holds one signing key
// configuration for every space it has.
func testAccSnapshotSigningKeyConfiguration() {
	if octoClient == nil {
		return
	}

	configuration, err := getSigningKeyConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the signing key configuration before changing it: %s", err))
	}

	signingKeyConfigurationHeld = configuration
}

// testAccCheckSigningKeyConfigurationRestored puts the signing key
// configuration of the instance back as it was found, and fails when that did
// not take.
func testAccCheckSigningKeyConfigurationRestored(_ *terraform.State) error {
	if signingKeyConfigurationHeld == nil {
		return fmt.Errorf("the signing key configuration of the instance was never captured, so it cannot be restored")
	}

	if _, err := modifySigningKeyConfiguration(octoClient, signingKeyConfigurationHeld); err != nil {
		return fmt.Errorf("error restoring the signing key configuration: %s", err)
	}

	configuration, err := getSigningKeyConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving signing key configuration: %s", err)
	}

	if diff := signingKeyConfigurationDifference(signingKeyConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the signing key configuration was not restored: %s", diff)
	}

	return nil
}

// testAccCheckSigningKeyConfigurationLeftAlone asks the instance at the end of a
// test whether it still holds what it held before the test began, which is what
// a test writing nothing at all leaves behind.
func testAccCheckSigningKeyConfigurationLeftAlone(_ *terraform.State) error {
	if signingKeyConfigurationHeld == nil {
		return fmt.Errorf("the signing key configuration of the instance was never captured, so it cannot be compared")
	}

	configuration, err := getSigningKeyConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving signing key configuration: %s", err)
	}

	if diff := signingKeyConfigurationDifference(signingKeyConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the signing key configuration should have been left alone: %s", diff)
	}

	return nil
}

// signingKeyConfigurationDifference names the properties of two configurations
// that an instance does not report the same way.
func signingKeyConfigurationDifference(expected *signingKeyConfiguration, actual *signingKeyConfiguration) string {
	difference := ""

	if expected.ExpireAfterDays != actual.ExpireAfterDays {
		difference += fmt.Sprintf(" ExpireAfterDays should be %d but is %d,", expected.ExpireAfterDays, actual.ExpireAfterDays)
	}

	if expected.RevokeAfterDays != actual.RevokeAfterDays {
		difference += fmt.Sprintf(" RevokeAfterDays should be %d but is %d,", expected.RevokeAfterDays, actual.RevokeAfterDays)
	}

	if expected.PublicKeyHostingLocation != actual.PublicKeyHostingLocation {
		difference += fmt.Sprintf(" PublicKeyHostingLocation should be %s but is %s,", expected.PublicKeyHostingLocation, actual.PublicKeyHostingLocation)
	}

	return difference
}

// testAccCheckSigningKeyConfigurationUnchanged asks the instance whether it
// still holds what it was captured as holding before a test wrote to it.
func testAccCheckSigningKeyConfigurationUnchanged() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if signingKeyConfigurationHeld == nil {
			return fmt.Errorf("the signing key configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getSigningKeyConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving signing key configuration: %s", err)
		}

		if diff := signingKeyConfigurationDifference(signingKeyConfigurationHeld, configuration); diff != "" {
			return fmt.Errorf("the signing key configuration should not have changed: %s", diff)
		}

		return nil
	}
}

// testAccCheckSigningKeyConfigurationDays asks the instance what span it rotates
// its signing keys on.
func testAccCheckSigningKeyConfigurationDays(expireAfterDays int, revokeAfterDays int) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getSigningKeyConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving signing key configuration: %s", err)
		}

		if configuration.ExpireAfterDays != expireAfterDays {
			return fmt.Errorf("the signing key configuration should hold expire_after_days %d, but holds %d", expireAfterDays, configuration.ExpireAfterDays)
		}

		if configuration.RevokeAfterDays != revokeAfterDays {
			return fmt.Errorf("the signing key configuration should hold revoke_after_days %d, but holds %d", revokeAfterDays, configuration.RevokeAfterDays)
		}

		return nil
	}
}

// testAccCheckSigningKeyConfigurationHostingLocation asks the instance where it
// hosts the public halves of its signing keys.
func testAccCheckSigningKeyConfigurationHostingLocation(hostingLocation string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getSigningKeyConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving signing key configuration: %s", err)
		}

		if configuration.PublicKeyHostingLocation != hostingLocation {
			return fmt.Errorf("the signing key configuration should host its public keys %s, but hosts them %s", hostingLocation, configuration.PublicKeyHostingLocation)
		}

		return nil
	}
}

func testAccCompareSigningKeyConfigurationInt(name string, expected int, actual string) error {
	if fmt.Sprintf("%d", expected) != actual {
		return fmt.Errorf("the state should hold the %s the instance held, %q, but holds %q", name, fmt.Sprintf("%d", expected), actual)
	}

	return nil
}

func testAccSigningKeyConfigurationEmptyConfig() string {
	return `
resource "octopusdeploy_signing_key_configuration" "acceptance" {}
`
}

func testAccSigningKeyConfigurationConfig(expireAfterDays int, revokeAfterDays int, hostingLocation string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_signing_key_configuration" "acceptance" {
  expire_after_days           = %d
  revoke_after_days           = %d
  public_key_hosting_location = %q
}
`, expireAfterDays, revokeAfterDays, hostingLocation)
}
