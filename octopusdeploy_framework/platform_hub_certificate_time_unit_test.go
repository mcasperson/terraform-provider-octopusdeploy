package octopusdeploy_framework

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// Octopus answers the create in UTC and later reads in the server's time zone;
// both must land on the same value.
func TestPlatformHubCertificateTimeIsUTC(t *testing.T) {
	created := platformHubCertificateTime("2036-12-18T03:10:02.000+00:00")
	read := platformHubCertificateTime("2036-12-17T21:10:02.000-06:00")

	require.Equal(t, types.StringValue("2036-12-18T03:10:02.000+00:00"), created)
	require.Equal(t, created, read)
}

func TestPlatformHubCertificateTimeKeepsWhatItCannotParse(t *testing.T) {
	require.Equal(t, types.StringValue("not a time"), platformHubCertificateTime("not a time"))
	require.True(t, platformHubCertificateTime("").IsNull())
}
