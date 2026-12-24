package internal

import (
	"fmt"
	"os"
	"strings"
)

const (
	DeprecationReversalsEnvVar             = "TF_OCTOPUS_DEPRECATION_REVERSALS"
	DeprecationKeyLifecycleRetentionPolicy = "octopusdeploy_lifecycles.retention_policy"
)

// IsDeprecatedResourceEnabled reads the environment on every call, so that a test can switch a reversal on for itself.
func IsDeprecatedResourceEnabled(deprecationKey string) bool {
	for _, key := range strings.Split(os.Getenv(DeprecationReversalsEnvVar), ",") {
		if key = strings.TrimSpace(key); key != "" && key == deprecationKey {
			return true
		}
	}
	return false
}

func GetDeprecatedResourceError(resourceName, deprecationKey string) error {
	return fmt.Errorf("the '%s' resource is deprecated and disabled. This resource will be permanently removed in a future version. To temporarily enable it, set the environment variable TF_OCTOPUS_DEPRECATION_REVERSALS=%s", resourceName, deprecationKey)
}
