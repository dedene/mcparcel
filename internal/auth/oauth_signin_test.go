package auth_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/dedene/mcparcel/internal/auth"
	"github.com/dedene/mcparcel/internal/config"
	"github.com/dedene/mcparcel/internal/testutil"
)

// openFixture serves an MCP endpoint that answers every request without a
// token, as Google Workspace's MCP servers answer initialize and tools/list,
// while publishing protected-resource metadata for it.
func openFixture(t *testing.T, o testutil.AuthServerOptions) *fixture {
	t.Helper()
	as := testutil.NewAuthServer(t, o)
	prm := as.Protect(http.NotFoundHandler(), "/mcp")
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mcp" {
			w.WriteHeader(200)
			return
		}
		prm.ServeHTTP(w, r)
	}))
	t.Cleanup(hs.Close)
	return &fixture{as: as, mcpURL: hs.URL + "/mcp", kr: &testutil.MemKeyring{}}
}

func TestSignInWithoutChallenge(t *testing.T) {
	f := openFixture(t, testutil.AuthServerOptions{Registration: true})
	b := newBrowser()
	h := f.handler(t, nil, auth.OAuthClient{}, b.login(), nil)
	if status, err := send(ctx(t), h, f.mcpURL); err != nil || status != 200 || h.SignedIn() || len(b.shown()) != 0 {
		t.Fatal(status, err, h.SignedIn(), b.shown())
	}
	if err := h.SignIn(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if p := b.page(t); p.status != 200 || !h.SignedIn() || len(b.shown()) != 1 {
		t.Fatal(p, h.SignedIn(), b.shown())
	}
	if s := f.stored(t); s.RefreshToken == "" || s.URL != f.mcpURL {
		t.Fatal(s)
	}
	// Signed in: the next request carries the token, no second browser flow.
	if err := h.SignIn(ctx(t)); err != nil || len(b.shown()) != 1 {
		t.Fatal(err, b.shown())
	}
}

func TestSignInNeedsLoginMode(t *testing.T) {
	f := openFixture(t, testutil.AuthServerOptions{Registration: true})
	h := f.handler(t, nil, auth.OAuthClient{}, nil, nil)
	code(t, h.SignIn(ctx(t)), "auth_required")
}

func TestAuthorizationParamsOnSignInURL(t *testing.T) {
	f := newFixture(t, testutil.AuthServerOptions{Registration: true})
	b := newBrowser()
	a := &config.OAuth{Type: "oauth", Scopes: []string{"read"}, AuthorizationParams: map[string]string{"access_type": "offline", "prompt": "consent"}}
	h := f.handler(t, a, auth.OAuthClient{}, b.login(), nil)
	if status, err := send(ctx(t), h, f.mcpURL); err != nil || status != 200 {
		t.Fatal(status, err)
	}
	shown := b.shown()
	if len(shown) != 1 {
		t.Fatal(shown)
	}
	u, err := url.Parse(shown[0])
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("access_type") != "offline" || q.Get("prompt") != "consent" || !slices.Contains(strings.Fields(q.Get("scope")), "read") || q.Get("code_challenge") == "" || q.Get("state") == "" {
		t.Fatal(q)
	}
}
