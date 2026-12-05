package runtime

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/dedene/mcparcel/internal/auth"
	"github.com/dedene/mcparcel/internal/config"
	"github.com/dedene/mcparcel/internal/testutil"
)

// callsOnlyRig serves the fixture MCP server like Google Workspace's MCP
// servers: initialize and tools/list need no token, tools/call does.
func callsOnlyRig(t *testing.T, marked bool) (*poolRig, *testutil.AuthServer, *testutil.MemKeyring) {
	t.Helper()
	r := newRig(t)
	as := testutil.NewAuthServer(t, testutil.AuthServerOptions{ClientID: "pre-id"})
	server := testutil.NewFixtureServer()
	open := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	protected := as.Protect(open, "/mcp")
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/mcp" || req.Method != http.MethodPost {
			protected.ServeHTTP(w, req)
			return
		}
		body, _ := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
		var msg struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(body, &msg) == nil && msg.Method == "tools/call" {
			protected.ServeHTTP(w, req)
			return
		}
		open.ServeHTTP(w, req)
	}))
	t.Cleanup(func() {
		if r.h != nil {
			_ = r.h.Shutdown(testCtx(t), true)
		}
		hs.Close()
	})
	c := config.Connection{Transport: config.Transport{HTTP: &config.HTTP{URL: config.Literal(hs.URL + "/mcp"), AllowInsecureHTTP: "loopback"}}}
	if marked {
		id := config.Literal("pre-id")
		c.Auth = &config.OAuth{Type: "oauth", ClientID: &id}
	}
	r.personal.Connections["a"] = c
	kr := &testutil.MemKeyring{}
	r.opts.Keyring = kr
	return r, as, kr
}

// A marked connection signs in through auth <mcp> even though its server
// never challenged initialize or tools/list; its calls then carry the token.
func TestPoolLoginMarkedSignsInWithoutChallenge(t *testing.T) {
	r, _, kr := callsOnlyRig(t, true)
	r.start()
	b := &loginBrowser{visit: true}
	res := r.login(testCtx(t), b, false)
	success(t, res)
	var d AuthData
	if e := json.Unmarshal(res.Data, &d); e != nil || d.SignedIn == nil || !*d.SignedIn {
		t.Fatal(string(res.Data), e)
	}
	b.wg.Wait()
	if b.count() != 1 {
		t.Fatal("auth urls", b.count())
	}
	if s, e := auth.LoadOAuth(testCtx(t), kr, "local:a"); e != nil || s.RefreshToken == "" {
		t.Fatal("no stored session", e)
	}
	count(t, r.call(testCtx(t), "a", "counter"))
}

// An unmarked connection whose server never asks keeps its old answer: no
// browser, nothing stored.
func TestPoolLoginUnmarkedWithoutChallengeStoresNothing(t *testing.T) {
	r, _, kr := callsOnlyRig(t, false)
	r.start()
	b := &loginBrowser{visit: true}
	res := r.login(testCtx(t), b, false)
	success(t, res)
	var d AuthData
	if e := json.Unmarshal(res.Data, &d); e != nil || d.SignedIn == nil || *d.SignedIn {
		t.Fatal(string(res.Data), e)
	}
	if b.count() != 0 {
		t.Fatal("auth urls", b.count())
	}
	if _, e := auth.LoadOAuth(testCtx(t), kr, "local:a"); e != auth.ErrNoSession {
		t.Fatal("stored", e)
	}
}
