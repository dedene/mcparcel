package config_test

import (
	"reflect"
	"testing"

	"github.com/dedene/mcparcel/internal/config"
)

// Each authorizationParams rule has an accept and a reject case, checked by
// both the Go decoder and schema/catalog.schema.json.
func TestAuthorizationParamsValidation(t *testing.T) {
	const (
		cc    = `"grant":"client_credentials","tokenUrl":"https://ws.example.invalid/oauth/token",`
		creds = `"clientId":{"secret":"env:CC_ID"},"clientSecret":{"secret":"env:CC_SECRET"}`
		path  = "connections.front.auth.authorizationParams"
	)
	for _, tt := range []struct {
		name, auth      string
		schema, goValid bool
		path            string
	}{
		{"accept/googleOffline", creds + `,"authorizationParams":{"access_type":"offline","prompt":"consent"}`, true, true, ""},
		{"accept/emptyValue", creds + `,"authorizationParams":{"hd":""}`, true, true, ""},
		{"reject/notObject", creds + `,"authorizationParams":["access_type"]`, false, false, path},
		{"reject/nonStringValue", creds + `,"authorizationParams":{"max_age":0}`, false, false, path + ".max_age"},
		{"reject/reservedScope", creds + `,"authorizationParams":{"scope":"openid"}`, false, false, path},
		{"reject/reservedRedirect", creds + `,"authorizationParams":{"redirect_uri":"http://127.0.0.1/x"}`, false, false, path},
		{"reject/reservedResource", creds + `,"authorizationParams":{"resource":"https://other.invalid"}`, false, false, path},
		{"reject/reservedState", creds + `,"authorizationParams":{"state":"fixed"}`, false, false, path},
		{"reject/reservedUppercase", creds + `,"authorizationParams":{"Client_ID":"other"}`, true, false, path},
		{"reject/spaceInName", creds + `,"authorizationParams":{"access type":"offline"}`, false, false, path},
		{"reject/controlInValue", creds + `,"authorizationParams":{"prompt":"con\nsent"}`, false, false, path},
		{"reject/clientCredentials", cc + creds + `,"authorizationParams":{"access_type":"offline"}`, false, false, path},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config.CheckCatalogCase(t, ccDoc(tt.auth, ""), tt.schema, tt.goValid, tt.path)
		})
	}
}

func TestAuthorizationParamsDecoded(t *testing.T) {
	c, err := config.DecodeCatalog([]byte(ccDoc(`"clientId":"web","authorizationParams":{"access_type":"offline","prompt":"consent"}`, "")))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"access_type": "offline", "prompt": "consent"}
	if got := c.Connections["front"].Auth.AuthorizationParams; !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

// The parameters shape the sign-in, so changing them needs a review.
func TestAuthorizationParamsExecutionChanged(t *testing.T) {
	c, err := config.DecodeCatalog([]byte(ccDoc(`"clientId":"web","authorizationParams":{"access_type":"offline"}`, "")))
	if err != nil {
		t.Fatal(err)
	}
	a := c.Connections["front"]
	b := a
	auth := *a.Auth
	auth.AuthorizationParams = map[string]string{"access_type": "online"}
	b.Auth = &auth
	if !config.ExecutionChanged(a, b) {
		t.Fatal("not flagged")
	}
}
