package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const deployKeyJSON = `{"app":"shop","public_key":"ssh-ed25519 AAAAC3 shop@cipi","type":"ed25519","fingerprint":"SHA256:new",
"repository":"git@github.com:acme/shop.git","branch":"main","public_repository":false,"needed":true,
"provider":"github","provider_label":"GitHub","token":true,"registered":true,"key_id":"100",
"title":"cipi:shop","where":["GitHub: repository → Settings → Deploy keys → Add deploy key"]`

func TestDeployKeyDecodes(t *testing.T) {
	var k DeployKey
	if err := json.Unmarshal([]byte(deployKeyJSON+`}`), &k); err != nil {
		t.Fatal(err)
	}
	if k.App != "shop" || *k.PublicKey != "ssh-ed25519 AAAAC3 shop@cipi" || *k.Fingerprint != "SHA256:new" || !k.Needed || !k.Token || !k.Registered {
		t.Errorf("key: %+v", k)
	}
	if k.KeyID == nil || *k.KeyID != "100" || len(k.Where) != 1 || k.Regenerated {
		t.Errorf("key id, where: %+v", k)
	}

	// A provider's number, and what an app without a key has.
	if err := json.Unmarshal([]byte(`{"app":"docs","key_id":4711,"public_key":null,"needed":false,"where":[]}`), &k); err != nil {
		t.Fatal(err)
	}
	if k.KeyID == nil || *k.KeyID != "4711" || k.PublicKey != nil || k.Needed {
		t.Errorf("a number as key id: %+v", k)
	}
	if err := json.Unmarshal([]byte(`{"app":"docs","key_id":null}`), &k); err != nil || k.KeyID != nil {
		t.Errorf("no key id: %+v %v", k.KeyID, err)
	}
}

func TestDeployKeyRequests(t *testing.T) {
	type call struct{ method, path, body string }
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.Path, strings.TrimSpace(string(b))})
		switch {
		case r.Method == "GET":
			_, _ = w.Write([]byte(`{"data":` + deployKeyJSON + `}}`))
		case strings.Contains(string(b), `"manual":true`):
			// The object as it is, without "data": read all the same.
			_, _ = w.Write([]byte(`{"app":"shop","public_key":"ssh-ed25519 MANUAL shop@cipi","needed":true,"registered":false,"regenerated":true,"manual":true,
"previous_fingerprint":"SHA256:old","repository_access":null,"where":["GitHub: repository → Settings → Deploy keys → Add deploy key"]}`))
		default:
			w.WriteHeader(422)
			_, _ = w.Write([]byte(`{"error":"GitHub did not take the new key: GitHub deploy key failed (HTTP 404)","forge_refused":true,"hint":"manual"}`))
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Token: "t", HTTPClient: srv.Client()}

	k, err := c.DeployKey("shop")
	if err != nil || k.App != "shop" || !k.Registered || *k.KeyID != "100" {
		t.Fatalf("show: %+v %v", k, err)
	}

	_, err = c.RegenerateDeployKey("shop", false)
	if !DeployKeyForgeRefused(err) {
		t.Fatalf("the forge refused: %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Hint != "manual" || !strings.Contains(apiErr.ErrorText, "HTTP 404") {
		t.Errorf("the refusal: %+v", apiErr)
	}

	k, err = c.RegenerateDeployKey("shop", true)
	if err != nil || !k.Manual || !k.Regenerated || k.Registered || k.RepositoryAccess != nil || *k.PreviousFingerprint != "SHA256:old" {
		t.Fatalf("manual: %+v %v", k, err)
	}

	want := []call{
		{"GET", "/api/apps/shop/deploy-key", ""},
		{"POST", "/api/apps/shop/deploy-key/regenerate", `{"manual":false}`},
		{"POST", "/api/apps/shop/deploy-key/regenerate", `{"manual":true}`},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("calls: %+v", calls)
	}
}

func TestDeployKeyForgeRefusedIsThatAnswerOnly(t *testing.T) {
	for _, err := range []error{
		nil,
		errors.New("HTTP 422: no"),
		&APIError{Status: 422, ErrorText: "a deploy of 'shop' is running"},
		&APIError{Status: 500, ErrorText: "x", ForgeRefused: true},
	} {
		if DeployKeyForgeRefused(err) {
			t.Errorf("taken for a refusal of the forge: %v", err)
		}
	}
	// What the API said before 1.62 is read as before.
	var e APIError
	if err := json.Unmarshal([]byte(`{"error":"no","reasons":["no"]}`), &e); err != nil || e.ForgeRefused || e.Hint != "" || len(e.Reasons) != 1 {
		t.Errorf("an older error: %+v %v", e, err)
	}
}

func TestDeployBody(t *testing.T) {
	if b, err := DeployBody(0); err != nil || b != nil {
		t.Errorf("no verbosity sends no body: %v %v", b, err)
	}
	for v := 1; v <= 3; v++ {
		b, err := DeployBody(v)
		if err != nil || len(b) != 1 || b["verbose"] != v {
			t.Errorf("verbose %d: %v %v", v, b, err)
		}
	}
	for _, bad := range []int{-1, 4, 9} {
		if _, err := DeployBody(bad); err == nil || !strings.Contains(err.Error(), "-v, -vv or -vvv") {
			t.Errorf("verbose %d accepted: %v", bad, err)
		}
	}
}
