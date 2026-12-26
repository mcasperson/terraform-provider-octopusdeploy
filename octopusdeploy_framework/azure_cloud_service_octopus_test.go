package octopusdeploy_framework

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// azureCloudServiceOctopus puts back what Octopus removed in 2026.2.4271, so that Azure cloud service targets can be
// tested at all. It passes everything on to the real server, which stores each target as a cloud region, and handles
// the endpoint itself in the way of the removed AzureCloudServiceEndpointMapper and AzureCloudServiceEndpointValidator.
// The names, scopes, modes and errors of the targets are those of the real server.
type azureCloudServiceOctopus struct {
	proxy *httputil.ReverseProxy

	mutex     sync.Mutex
	version   string
	endpoints map[string]map[string]any
	writes    int
}

const (
	// the last version that created these targets, the last one that held them, and one that converted them
	azureCloudServiceSupported = "2024.4.4850"
	azureCloudServiceRetired   = "2026.2.4270"
	azureCloudServiceRemoved   = "2026.2.4271"
)

var azureCloudServiceMachinePath = regexp.MustCompile(`(?i)/machines(?:/(machines-[0-9]+))?$`)

func newAzureCloudServiceOctopus(target *url.URL, version string) *azureCloudServiceOctopus {
	octopus := &azureCloudServiceOctopus{version: version, endpoints: map[string]map[string]any{}}
	octopus.proxy = httputil.NewSingleHostReverseProxy(target)
	octopus.proxy.ModifyResponse = octopus.modifyResponse
	return octopus
}

// use changes the version of the server. The upgrade to the version without these targets turned each of them into a
// cloud region (Script0726MigrateAzureCloudService), which is what the real server holds.
func (o *azureCloudServiceOctopus) use(version string) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	o.version = version
	if version == azureCloudServiceRemoved {
		o.endpoints = map[string]map[string]any{}
	}
}

func (o *azureCloudServiceOctopus) endpoint(id string) map[string]any {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	return o.endpoints[strings.ToLower(id)]
}

// writeCount says how many targets were created or updated.
func (o *azureCloudServiceOctopus) writeCount() int {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	return o.writes
}

func (o *azureCloudServiceOctopus) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := azureCloudServiceMachinePath.FindStringSubmatch(r.URL.Path)
	r.Header.Del("Accept-Encoding")
	if path == nil || (r.Method != http.MethodPost && r.Method != http.MethodPut) {
		o.proxy.ServeHTTP(w, r)
		return
	}

	body, _ := io.ReadAll(r.Body)
	document := map[string]any{}
	_ = json.Unmarshal(body, &document)
	endpoint, _ := document["Endpoint"].(map[string]any)

	o.mutex.Lock()
	version := o.version
	o.writes++
	o.mutex.Unlock()

	if endpoint["CommunicationStyle"] == "AzureCloudService" && version != azureCloudServiceRemoved {
		if r.Method == http.MethodPost && version == azureCloudServiceRetired {
			refuseAzureCloudService(w, "Microsoft has retired Azure Cloud Services, as such no new Azure Cloud Service Deployment Targets can be created. See https://oc.to/AzureCloudServicesRetirement .")
			return
		}
		held := map[string]any{"CommunicationStyle": "AzureCloudService"}
		for _, name := range []string{"AccountId", "CloudServiceName", "StorageAccountName", "Slot", "DefaultWorkerPoolId"} {
			text, _ := endpoint[name].(string)
			if name != "AccountId" && name != "DefaultWorkerPoolId" {
				text = strings.TrimSpace(text)
			}
			held[name] = text
		}
		for _, name := range []string{"SwapIfPossible", "UseCurrentInstanceCount"} {
			held[name] = endpoint[name] == true
		}
		for name, message := range map[string]string{"AccountId": "Please specify an account.", "CloudServiceName": "Please specify the cloud service name.", "StorageAccountName": "Please specify a storage account."} {
			if held[name] == "" {
				refuseAzureCloudService(w, message)
				return
			}
		}
		document["Endpoint"] = map[string]any{"CommunicationStyle": "None"}
		body, _ = json.Marshal(document)
		r = r.WithContext(contextWithAzureEndpoint(r.Context(), held))
	}

	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	o.proxy.ServeHTTP(w, r)
}

func (o *azureCloudServiceOctopus) modifyResponse(response *http.Response) error {
	path := strings.TrimSuffix(response.Request.URL.Path, "/")
	isRoot := strings.EqualFold(path, "/api")
	if response.StatusCode >= 300 || (!isRoot && !azureCloudServiceMachinePath.MatchString(path)) {
		return nil
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	document := map[string]any{}
	if json.Unmarshal(body, &document) == nil {
		o.mutex.Lock()
		if isRoot {
			document["Version"] = o.version
		}
		restore := func(machine map[string]any) {
			id, _ := machine["Id"].(string)
			if held := azureEndpointOf(response.Request.Context()); held != nil {
				o.endpoints[strings.ToLower(id)] = held
			}
			if held, ok := o.endpoints[strings.ToLower(id)]; ok {
				machine["Endpoint"] = held
			}
		}
		if items, ok := document["Items"].([]any); ok {
			for _, item := range items {
				restore(item.(map[string]any))
			}
		} else if !isRoot {
			restore(document)
		}
		o.mutex.Unlock()
		body, _ = json.Marshal(document)
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	response.ContentLength = int64(len(body))
	response.Header.Del("Content-Length")
	return nil
}

type azureEndpointKey struct{}

func contextWithAzureEndpoint(ctx context.Context, endpoint map[string]any) context.Context {
	return context.WithValue(ctx, azureEndpointKey{}, endpoint)
}

func azureEndpointOf(ctx context.Context) map[string]any {
	endpoint, _ := ctx.Value(azureEndpointKey{}).(map[string]any)
	return endpoint
}

func refuseAzureCloudService(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]any{"ErrorMessage": "There was a problem with your request.", "Errors": []string{message}})
}
