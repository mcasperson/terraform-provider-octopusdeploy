package octopusdeploy_framework

import (
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/resources"
)

// The Platform Hub account endpoints, used directly for the account types the
// go-octopusdeploy platformhubaccounts package does not model (Azure
// Subscription and GCP OpenID Connect). That package refuses to decode an
// account type it does not know, so these documents are decoded here.
//
// Octopus describes the documents as {Id, Name, Description, Slug, Details}, but
// AccountResourceConverter and AccountCommandConverter (Octopus.Core/Serialization/Json)
// flatten Details into the top level in both directions, so the wire format is
// one flat object carrying AccountType and the type specific fields alongside
// the name. The create endpoint answers with the new account's Id only and the
// modify endpoint with an empty body, so both are followed by a read.

func platformHubAccountsPath() string {
	return "/api/platformhub/accounts"
}

func platformHubAccountPath(accountID string) string {
	return fmt.Sprintf("%s/%s", platformHubAccountsPath(), url.PathEscape(accountID))
}

// platformHubAccountCreated is the body the create endpoint answers with.
type platformHubAccountCreated struct {
	ID string `json:"Id"`
}

// platformHubAccountSummary carries the fields every Platform Hub account shares,
// used to check the type of an account before it is read into a resource.
type platformHubAccountSummary struct {
	ID          string `json:"Id"`
	Name        string `json:"Name"`
	AccountType string `json:"AccountType"`
}

func createPlatformHubAccount(client newclient.Client, request any) (string, error) {
	created, err := newclient.Post[platformHubAccountCreated](client.HttpSession(), platformHubAccountsPath(), request)
	if err != nil {
		return "", err
	}
	if created == nil || created.ID == "" {
		return "", fmt.Errorf("Octopus created the Platform Hub account but did not answer with its ID")
	}

	return created.ID, nil
}

func getPlatformHubAccount[T any](client newclient.Client, accountID string) (*T, error) {
	return newclient.Get[T](client.HttpSession(), platformHubAccountPath(accountID))
}

func modifyPlatformHubAccount(client newclient.Client, accountID string, request any) error {
	// The modify endpoint answers with an empty object, which is read into a
	// summary that is discarded.
	_, err := newclient.Put[platformHubAccountSummary](client.HttpSession(), platformHubAccountPath(accountID), request)
	return err
}

func deletePlatformHubAccount(client newclient.Client, accountID string) error {
	return newclient.Delete(client.HttpSession(), platformHubAccountPath(accountID))
}

// platformHubAccountsOfTypePath asks for every account of one type. The type is
// sent as the accountType query parameter the list endpoint documents, and
// applied again by the caller in case a server ignores it.
func platformHubAccountsOfTypePath(accountType string) string {
	return fmt.Sprintf("%s?skip=0&take=%d&accountType=%s", platformHubAccountsPath(), math.MaxInt32, url.QueryEscape(accountType))
}

// listPlatformHubAccounts reads every Platform Hub account of one type. More than
// a page is asked for because the data sources filter by ids and exact name
// themselves, so they need the whole result set rather than one page of it.
func listPlatformHubAccounts[T any](client newclient.Client, accountType string, typeOf func(*T) string) ([]*T, error) {
	response, err := newclient.Get[resources.Resources[*T]](client.HttpSession(), platformHubAccountsOfTypePath(accountType))
	if err != nil {
		return nil, err
	}

	accounts := make([]*T, 0, len(response.Items))
	for _, account := range response.Items {
		if account == nil || typeOf(account) != accountType {
			continue
		}
		accounts = append(accounts, account)
	}

	return accounts, nil
}

// filterPlatformHubAccounts narrows a result set to the requested ids, exact name
// and partial name. Octopus matches its name filter without regard to case and
// has no ids filter, so all three are applied here.
func filterPlatformHubAccounts[T any](found []*T, idOf func(*T) string, nameOf func(*T) string, ids []string, name string, partialName string) []*T {
	filtered := make([]*T, 0, len(found))

	for _, account := range found {
		if len(ids) > 0 && !slices.Contains(ids, idOf(account)) {
			continue
		}
		if strings.TrimSpace(name) != "" && nameOf(account) != name {
			continue
		}
		if strings.TrimSpace(partialName) != "" && !strings.Contains(strings.ToLower(nameOf(account)), strings.ToLower(partialName)) {
			continue
		}

		filtered = append(filtered, account)
	}

	return filtered
}

// pagePlatformHubAccounts applies skip and take to a result set that was filtered
// locally.
func pagePlatformHubAccounts[T any](found []*T, skip int64, take int64) []*T {
	if skip >= int64(len(found)) {
		return []*T{}
	}
	if skip > 0 {
		found = found[skip:]
	}
	if take > 0 && take < int64(len(found)) {
		found = found[:take]
	}

	return found
}
