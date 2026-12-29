package main

// AI agents: connecting one by signing in, and what its tools read and do. The MCP SDK's own client calls them.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitshare/internal/config"
)

const (
	localURL      = "http://localhost"
	agentRedirect = "http://localhost:7/callback"
	agentVerifier = "a-verifier-of-at-least-forty-three-characters-0123"
)

// agentHost serves the document an agent describes itself with, on this machine: only an app at localhost fetches it.
func agentHost(t *testing.T) (clientID string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "http://" + r.Host + "/client.json", "client_name": "Test agent",
			"redirect_uris": []string{"http://localhost/callback"}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/client.json"
}

// atLocalhost serves a's database at localhost, with set too.
func (a *testApp) atLocalhost(t *testing.T, set func(*config.Config)) *testApp {
	return a.restarted(t, func(c *config.Config) { set(c); c.AppURL = localURL })
}

// at is c, with its session, on another server of the same database.
func (c *client) at(app *testApp) *client {
	moved := app.client(c.t)
	moved.http.Jar = c.http.Jar
	if c.base == appURL {
		moved.base = appURL
	}
	return moved
}

type agentTokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string
}

// connectAgent has c let an agent in with scopes, and is the tokens the agent gets.
func connectAgent(t *testing.T, c *client, clientID string, scopes ...string) agentTokens {
	t.Helper()
	sum := sha256.Sum256([]byte(agentVerifier))
	ask := map[string]string{"response_type": "code", "client_id": clientID, "redirect_uri": agentRedirect, "state": "st", "scope": "read write",
		"resource": localURL + "/mcp", "code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256"}
	var consent struct {
		Name   string
		Scopes []string
	}
	want(t, "consent", c.do("POST", "/api/me/agents/consent", ask, &consent), http.StatusOK)
	if consent.Name != "Test agent" || !slices.Equal(consent.Scopes, []string{"read", "write"}) {
		t.Fatalf("consent %+v", consent)
	}
	var to struct{ Redirect string }
	want(t, "allow", c.do("POST", "/api/me/agents", map[string]any{"request": ask, "scopes": scopes}, &to), http.StatusOK)
	back, err := url.Parse(to.Redirect)
	if err != nil || !strings.HasPrefix(to.Redirect, agentRedirect+"?") || back.Query().Get("state") != "st" || back.Query().Get("iss") != localURL {
		t.Fatalf("back to the agent at %q", to.Redirect)
	}
	return trade(t, c.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {back.Query().Get("code")},
		"redirect_uri": {agentRedirect}, "code_verifier": {agentVerifier}, "resource": {localURL + "/mcp"}}, c.http)
}

// trade gets tokens for a code or a refresh token.
func trade(t *testing.T, base string, form url.Values, by *http.Client) agentTokens {
	t.Helper()
	res, err := by.PostForm(base+"/api/auth/agents/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out agentTokens
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("tokens: %d %v", res.StatusCode, err)
	}
	return out
}

func dial(app *testApp, token string) (*mcp.ClientSession, error) {
	return mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{Endpoint: app.url + "/mcp", HTTPClient: &http.Client{Transport: bearer{token, http.DefaultTransport}}, DisableStandaloneSSE: true}, nil)
}

// mcpClient is an agent talking to the app's tools with its token.
type mcpClient struct {
	t *testing.T
	s *mcp.ClientSession
}

func (a *testApp) agent(t *testing.T, token string) mcpClient {
	t.Helper()
	s, err := dial(a, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return mcpClient{t, s}
}

func (c mcpClient) tools() []string {
	c.t.Helper()
	res, err := c.s.ListTools(c.t.Context(), nil)
	if err != nil {
		c.t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func (c mcpClient) result(tool string, in map[string]any) *mcp.CallToolResult {
	c.t.Helper()
	res, err := c.s.CallTool(c.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		c.t.Fatalf("%s: %v", tool, err)
	}
	return res
}

// call calls a tool and decodes what it answers.
func (c mcpClient) call(tool string, in map[string]any, out any) {
	c.t.Helper()
	res := c.result(tool, in)
	if res.IsError {
		c.t.Fatalf("%s: %s", tool, said(res))
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, out); err != nil {
		c.t.Fatalf("%s: %v: %s", tool, err, raw)
	}
}

// refused checks that a tool refuses, saying part.
func (c mcpClient) refused(tool string, in map[string]any, part string) {
	c.t.Helper()
	if res := c.result(tool, in); !res.IsError || !strings.Contains(said(res), part) {
		c.t.Errorf("%s %v: error %v, %q; want %q", tool, in, res.IsError, said(res), part)
	}
}

func said(res *mcp.CallToolResult) string {
	var out strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			out.WriteString(t.Text)
		}
	}
	return out.String()
}

type toolShare struct {
	ID, Name, State, EndReason, Link, PasswordAt string
	Password, Yours, DeleteFileOnEnd             bool
	Downloads, MaxDownloads, FileCount           int
	Files                                        []string
	ExpiresAt                                    time.Time
}

type toolShares struct {
	Shares []toolShare
	Total  int
	Next   int
}

// raw is what a tool answers, as the agent gets it.
func (c mcpClient) raw(tool string, in map[string]any) string {
	c.t.Helper()
	res := c.result(tool, in)
	if res.IsError {
		c.t.Fatalf("%s: %s", tool, said(res))
	}
	b, _ := json.Marshal(res)
	return string(b)
}

// Ana's agent finds a file, shares it, changes the share and ends it. It is never told a password, an existing link or
// a recipient's address, and the files stay. Bo's, let only read, sees the library and changes nothing.
func TestJourneyAgent(t *testing.T) {
	first := newTestApp(t)
	adm := first.setUp(t)
	bo := first.join(t, adm, "bo@kipitshare.test", "Bo")
	app := first.atLocalhost(t, func(*config.Config) {})
	ana := first.join(t, adm, "ana@kipitshare.test", "Ana").at(app)
	agent := agentHost(t)

	if _, err := dial(app, "guess"); err == nil {
		t.Fatal("a made-up token connects")
	}
	if _, err := dial(app, newToken(t, ana, "script").Secret); err == nil {
		t.Fatal("an API token connects")
	}
	tokens := connectAgent(t, ana, agent, "read", "write")
	tokens = trade(t, app.url, url.Values{"grant_type": {"refresh_token"}, "client_id": {agent}, "refresh_token": {tokens.Refresh}}, http.DefaultClient)
	c := app.agent(t, tokens.Access)
	if got := c.tools(); len(got) != 6 {
		t.Errorf("tools = %v", got)
	}
	// The agent's token opens its tools alone, not the API.
	bot := app.bot(t, tokens.Access)
	want(t, "the API with an agent's token", bot.do("GET", "/api/v1/files", nil, nil), http.StatusUnauthorized, "invalid_token")

	want(t, "upload", ana.raw("POST", "/api/v1/files?name=Holiday.mkv", strings.NewReader("the film"), nil), http.StatusCreated)
	want(t, "upload", ana.raw("POST", "/api/v1/files?name=notes.txt", strings.NewReader("notes"), nil), http.StatusCreated)
	var files struct {
		Files []struct {
			ID, Path string
			Size     int64
		}
		Total int
	}
	c.call("list_files", map[string]any{"query": "holiday"}, &files)
	if files.Total != 1 || files.Files[0].Path != "Holiday.mkv" || files.Files[0].Size != 8 {
		t.Fatalf("files %+v", files)
	}
	film := files.Files[0].ID

	// The new share: one download for a week, a password only Ana sees, the file kept.
	var sh toolShare
	c.call("create_share", map[string]any{"fileIds": []string{film}, "name": "For Zoe"}, &sh)
	if !sh.Password || !sh.Yours || sh.DeleteFileOnEnd || sh.MaxDownloads != 1 || sh.State != "active" || sh.Name != "For Zoe" ||
		!sh.ExpiresAt.Equal(app.clock.Now().Add(7*24*time.Hour)) || sh.PasswordAt != localURL+"/shares" {
		t.Fatalf("new share %+v", sh)
	}
	id := sh.Link[strings.LastIndex(sh.Link, "/")+1:]
	var pw struct{ Password string }
	want(t, "its password, for ana", ana.do("GET", "/api/v1/shares/"+id+"/password", nil, &pw), http.StatusOK)
	if len(pw.Password) != 14 {
		t.Fatalf("password %q", pw.Password)
	}

	// Ana's own shares: one deletes its file when it ends, one asks no password.
	var deletes, open share
	want(t, "a share that deletes", ana.do("POST", "/api/v1/shares", map[string]any{"fileId": film, "password": "maple river", "maxDownloads": 3,
		"expiresIn": 86400, "deleteFileOnEnd": true}, &deletes), http.StatusCreated)
	want(t, "an open one", ana.do("POST", "/api/v1/shares", map[string]any{"fileId": film, "expiresIn": 86400, "deleteFileOnEnd": false}, &open), http.StatusCreated)
	zoe := app.recipient(t)
	want(t, "a wrong password", zoe.raw("POST", "/d/"+id+"/unlock", strings.NewReader(`{"password":"no"}`), nil), http.StatusUnauthorized)

	// Nothing it reads opens a share, nor says where a recipient is.
	for tool, in := range map[string]map[string]any{"list_files": nil, "list_shares": {"state": "all"}, "list_activity": nil} {
		got := c.raw(tool, in)
		for what, secret := range map[string]string{"a share's link": id, "another's": deletes.ID, "an open one's": open.ID,
			"a password": pw.Password, "ana's password": "maple river", "an address": "127.0.0.1"} {
			if strings.Contains(got, secret) {
				t.Errorf("%s tells %s: %s", tool, what, got)
			}
		}
	}
	if got := c.raw("list_activity", nil); !strings.Contains(got, "wrong_password") || !strings.Contains(got, "Holiday.mkv") || !strings.Contains(got, sh.ID) {
		t.Errorf("activity %s", got)
	}

	var all toolShares
	c.call("list_shares", nil, &all)
	ref := map[string]string{}
	for _, s := range all.Shares {
		switch {
		case s.DeleteFileOnEnd:
			ref["deletes"] = s.ID
		case !s.Password:
			ref["open"] = s.ID
		}
	}
	if all.Total != 3 || len(ref) != 2 {
		t.Fatalf("shares %+v", all)
	}

	was := sh
	c.call("update_share", map[string]any{"id": sh.ID, "maxDownloads": 3, "days": 30}, &sh)
	if sh.MaxDownloads != 3 || sh.Name != "For Zoe" || !sh.ExpiresAt.After(was.ExpiresAt) || !sh.Password {
		t.Errorf("changed %+v", sh)
	}
	c.refused("update_share", map[string]any{"id": ref["open"], "days": 300}, "has no password")
	c.refused("update_share", map[string]any{"id": ref["deletes"], "maxDownloads": 1}, "can't end sooner")
	c.refused("update_share", map[string]any{"id": id, "days": 3}, "no such share") // the link's id is no name for it
	c.refused("update_share", map[string]any{"id": sh.ID, "days": 366}, "1 to 365")
	c.refused("update_share", map[string]any{"id": sh.ID, "maxDownloads": 0}, "check maxDownloads")
	c.refused("create_share", map[string]any{}, "give fileIds or folder")
	c.refused("create_share", map[string]any{"fileIds": []string{"nope"}}, "check fileIds")
	c.refused("create_share", map[string]any{"folder": "nowhere"}, "check folder")
	c.refused("create_share", map[string]any{"fileIds": []string{film}, "days": 0}, "1 to 365")
	c.refused("list_shares", map[string]any{"state": "odd"}, "active, ended or all")

	// Ended by the agent, each stops, and the film stays, once every session is over too.
	for _, r := range []string{sh.ID, ref["deletes"], ref["open"]} {
		var over toolShare
		c.call("end_share", map[string]any{"id": r}, &over)
		if over.State != "ended" || over.EndReason != "revoked" || over.DeleteFileOnEnd {
			t.Errorf("ended %+v", over)
		}
		c.refused("end_share", map[string]any{"id": r}, "has ended")
		c.refused("update_share", map[string]any{"id": r, "days": 30}, "has ended")
	}
	want(t, "the link", app.recipient(t).raw("GET", "/d/"+id+"/info", nil, nil), http.StatusNotFound)
	app.clock.add(72 * time.Hour)
	if err := app.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := ana.library()["Holiday.mkv"]; !ok {
		t.Error("the film went with the share the agent ended")
	}

	// Bo's reads; it can't change Ana's shares even when let write.
	readOnly := app.agent(t, connectAgent(t, bo.at(app), agent, "read").Access)
	if got := readOnly.tools(); !slices.Equal(got, []string{"list_activity", "list_files", "list_shares"}) {
		t.Errorf("granted to read, tools = %v", got)
	}
	c.call("create_share", map[string]any{"fileIds": []string{film}}, &sh)
	bos := app.agent(t, connectAgent(t, bo.at(app), agent, "read", "write").Access)
	bos.refused("end_share", map[string]any{"id": sh.ID}, "only the share's creator")
	bos.refused("update_share", map[string]any{"id": sh.ID, "days": 30}, "only the share's creator")
	bos.call("list_shares", nil, &all)
	if len(all.Shares) != 1 || all.Shares[0].Yours {
		t.Errorf("bo's agent sees %+v", all)
	}

	var agents []struct{ ID, Name string }
	want(t, "agents", ana.do("GET", "/api/me/agents", nil, &agents), http.StatusOK)
	if len(agents) != 1 || agents[0].Name != "Test agent" {
		t.Fatalf("agents %+v", agents)
	}
	want(t, "bo disconnects it", bo.at(app).do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNotFound, "not_found")
	want(t, "disconnect", ana.do("DELETE", "/api/me/agents/"+agents[0].ID, nil, nil), http.StatusNoContent)
	if _, err := dial(app, tokens.Access); err == nil {
		t.Error("disconnected, it still connects")
	}
}

// Whatever ends a person's sessions ends their agents: a new password here, a sign-out everywhere or a ban at kipitid.
func TestJourneyAgentEndsWithSessions(t *testing.T) {
	agent := agentHost(t)
	ends := func(t *testing.T, app *testApp, c *client, what string, end func()) {
		t.Helper()
		token := connectAgent(t, c, agent, "read").Access
		app.agent(t, token)
		end()
		if _, err := dial(app, token); err == nil {
			t.Errorf("after %s, the agent still connects", what)
		}
	}

	first := newTestApp(t)
	adm := first.setUp(t)
	app := first.atLocalhost(t, func(*config.Config) {})
	ana := first.join(t, adm, "ana@kipitshare.test", "Ana").at(app)
	ends(t, app, ana, "a new password", func() {
		want(t, "password", ana.do("PUT", "/api/me/password", map[string]string{"currentPassword": password, "password": "another good password"}, nil), http.StatusNoContent)
	})

	k := clienttest.NewKipitid(t, "kipitshare", oidcSecret)
	set := withOIDC(k.Provider, false)
	w := connectTo(t, k, newTestAppWith(t, set))
	cy := w.signIn("sub-cy", "Cy")
	local := w.app.atLocalhost(t, set)
	pull := func() {
		if err := local.sync(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ends(t, local, cy.at(local), "a sign-out everywhere", func() { k.SignOutEverywhere("sub-cy"); pull() })
	cy = w.signInFrom(&clienttest.User{Subject: "sub-cy"})
	ends(t, local, cy.at(local), "a ban", func() { k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy", Banned: true}); pull() })
}
