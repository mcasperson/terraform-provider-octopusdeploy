package octopusdeploy

import (
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func expandKubernetesCertificateAuthentication(values interface{}) *machines.KubernetesCertificateAuthentication {
	flattenedAuthentication := firstBlock(values)

	authentication := &machines.KubernetesCertificateAuthentication{
		ClientCertificate: blockValue[string](flattenedAuthentication, "client_certificate"),
	}

	authentication.AuthenticationType = "KubernetesCertificate"

	return authentication
}

func flattenKubernetesCertificateAuthentication(kubernetesCertificateAuthentication *machines.KubernetesCertificateAuthentication) []interface{} {
	if kubernetesCertificateAuthentication == nil {
		return nil
	}

	return []interface{}{map[string]interface{}{
		"client_certificate": kubernetesCertificateAuthentication.ClientCertificate,
	}}
}

func getKubernetesCertificateAuthenticationSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"client_certificate": {
			Optional: true,
			Type:     schema.TypeString,
		},
	}
}
