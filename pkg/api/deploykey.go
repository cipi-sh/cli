package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

// DeployKeyMinAPI is the cipi/api that reads and regenerates the deploy key
// of an app, takes the Deployer's verbosity on a deploy and uninstalls a
// database server (Cipi 5.34.0).
const DeployKeyMinAPI = "1.62.0"

// DeployKey is GET /api/apps/{name}/deploy-key: the SSH key the app reads its
// repository with. The fields after Where are filled by a regeneration.
type DeployKey struct {
	App              string  `json:"app"`
	PublicKey        *string `json:"public_key"`
	Type             *string `json:"type"`
	Fingerprint      *string `json:"fingerprint"`
	Repository       *string `json:"repository"`
	Branch           *string `json:"branch"`
	PublicRepository bool    `json:"public_repository"`
	// Needed is false for an app with no repository, or a public one.
	Needed        bool    `json:"needed"`
	Provider      *string `json:"provider"`
	ProviderLabel *string `json:"provider_label"`
	// Token: a token for that Git provider is saved on the server.
	Token bool `json:"token"`
	// Registered: Cipi put the key on the repository.
	Registered bool    `json:"registered"`
	KeyID      *string `json:"key_id"`
	Title      string  `json:"title,omitempty"`
	// Where says where to add the key by hand, one line each.
	Where []string `json:"where"`

	Regenerated         bool    `json:"regenerated,omitempty"`
	Manual              bool    `json:"manual,omitempty"`
	ForgeError          *string `json:"forge_error,omitempty"`
	PreviousFingerprint *string `json:"previous_fingerprint,omitempty"`
	PreviousRemoved     *bool   `json:"previous_removed,omitempty"`
	// RepositoryAccess: ok, nobranch, denied — null when the key was not put
	// on the repository, so nothing was tried.
	RepositoryAccess *string `json:"repository_access,omitempty"`
	RepositoryError  *string `json:"repository_error,omitempty"`
}

// UnmarshalJSON takes key_id as the string Cipi prints or the number a Git
// provider gives.
func (k *DeployKey) UnmarshalJSON(data []byte) error {
	type plain DeployKey
	aux := struct {
		*plain
		KeyID json.RawMessage `json:"key_id"`
	}{plain: (*plain)(k)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	k.KeyID = nil
	if len(aux.KeyID) > 0 && string(aux.KeyID) != "null" {
		var s string
		if json.Unmarshal(aux.KeyID, &s) != nil {
			s = string(aux.KeyID)
		}
		k.KeyID = &s
	}
	return nil
}

// DeployKeyPath is /api/apps/{name}/deploy-key, with a suffix or none.
func DeployKeyPath(app, suffix string) string {
	return "/api/apps/" + url.PathEscape(app) + "/deploy-key" + suffix
}

// DeployKeyRegenerateBody is the body of POST …/deploy-key/regenerate. With
// manual the Git provider is not asked at all: the key is made, and it is
// added to the repository by hand.
func DeployKeyRegenerateBody(manual bool) map[string]interface{} {
	return map[string]interface{}{"manual": manual}
}

// DeployKey reads the deploy key of an app.
func (c *Client) DeployKey(app string) (*DeployKey, error) {
	var raw json.RawMessage
	if err := c.Get(DeployKeyPath(app, ""), &raw); err != nil {
		return nil, err
	}
	return decodeDeployKey(raw)
}

// RegenerateDeployKey makes a new deploy key for an app: the old one stops
// reading the repository. The API answers when it is done (no job). When the
// Git provider does not take the new key nothing changes, and the error says
// so: see DeployKeyForgeRefused.
func (c *Client) RegenerateDeployKey(app string, manual bool) (*DeployKey, error) {
	var raw json.RawMessage
	if err := c.Post(DeployKeyPath(app, "/regenerate"), DeployKeyRegenerateBody(manual), &raw); err != nil {
		return nil, err
	}
	return decodeDeployKey(raw)
}

func decodeDeployKey(raw json.RawMessage) (*DeployKey, error) {
	var key DeployKey
	if err := json.Unmarshal(dataOf(raw), &key); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}
	return &key, nil
}

// dataOf is the object under "data" of an answer, or the answer itself when
// it has none.
func dataOf(raw json.RawMessage) json.RawMessage {
	var wrapped struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &wrapped) == nil && len(wrapped.Data) > 0 && wrapped.Data[0] == '{' {
		return wrapped.Data
	}
	return raw
}

// DeployKeyForgeRefused: the regeneration was refused because the Git
// provider did not take the new key — typically a saved token that may not
// manage that repository's deploy keys. Nothing changed on the server; a
// regeneration with manual goes on without the provider.
func DeployKeyForgeRefused(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == 422 && apiErr.ForgeRefused
}

// DeployMaxVerbose is the Deployer's highest verbosity: -vvv.
const DeployMaxVerbose = 3

// DeployBody is the body of POST /api/apps/{name}/deploy and …/deploy/rollback:
// nil for a deploy as it always was, {"verbose": 1–3} for the Deployer's -v,
// -vv, -vvv (Cipi 5.34.0, cipi/api 1.62).
func DeployBody(verbose int) (map[string]interface{}, error) {
	switch {
	case verbose == 0:
		return nil, nil
	case verbose < 0 || verbose > DeployMaxVerbose:
		return nil, fmt.Errorf("the verbosity is -v, -vv or -vvv (--verbose=1 to 3), not %d", verbose)
	}
	return map[string]interface{}{"verbose": verbose}, nil
}
