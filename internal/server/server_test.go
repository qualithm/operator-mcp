package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	operator "github.com/qualithm/operator-go"
)

const tok = "qm_tok_selector.verifier"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// record captures the last request a tool issued.
type record struct {
	method string
	path   string
	query  string
	body   string
}

// testServer returns a Server whose client answers every request with the given
// status and body, recording the request into rec when non-nil.
func testServer(t *testing.T, status int, body string, rec *record) *Server {
	t.Helper()
	return newServerWith(func(dryRun bool) (*operator.Client, error) {
		rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if rec != nil {
				rec.method = req.Method
				rec.path = req.URL.Path
				rec.query = req.URL.RawQuery
				if req.Body != nil {
					b, _ := io.ReadAll(req.Body)
					rec.body = string(b)
				}
			}
			return &http.Response{
				StatusCode: status,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{"Content-Type": []string{"application/json"}},
			}, nil
		})
		return operator.New(tok,
			operator.WithDryRun(dryRun),
			operator.WithHTTPClient(&http.Client{Transport: rt}),
			operator.WithTeam("team_1"),
		)
	})
}

func envelope(data string) string { return `{"data":` + data + `}` }

func ctx() context.Context { return context.Background() }

func TestNewRequiresToken(t *testing.T) {
	if _, err := New(Config{Token: ""}); err == nil {
		t.Fatal("expected error for empty token")
	}
	if _, err := New(Config{Token: "nope"}); err == nil {
		t.Fatal("expected error for token without prefix")
	}
	if _, err := New(Config{Token: tok, BaseURL: "https://example.test"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNewSendsVersionedUserAgent(t *testing.T) {
	var ua string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, envelope(`{"current":1,"last":1,"items":[]}`))
	}))
	t.Cleanup(api.Close)

	s, err := New(Config{Token: tok, BaseURL: api.URL, Team: "team_1", Version: "1.2.3"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	c, err := s.newClient(false)
	if err != nil {
		t.Fatalf("newClient: %v", err)
	}
	if _, err := c.ListAuthorities(ctx(), "", 1); err != nil {
		t.Fatalf("ListAuthorities: %v", err)
	}
	if !strings.HasPrefix(ua, "qualithm-mcp/1.2.3") {
		t.Errorf("User-Agent = %q, want prefix %q", ua, "qualithm-mcp/1.2.3")
	}
}

func TestMCPServerRegistersTools(t *testing.T) {
	s := testServer(t, 200, envelope("{}"), nil)
	srv := s.MCPServer("test")
	if srv == nil {
		t.Fatal("expected non-nil MCP server")
	}
}

func TestCodeForStatus(t *testing.T) {
	cases := map[int]string{
		401: codeAuth, 403: codeAuth,
		404: codeNotFound, 409: codeConflict, 429: codeRateLimited,
		500: codeAPI, 418: codeAPI, 503: codeUnavailable,
	}
	for status, want := range cases {
		if got := codeForStatus(status); got != want {
			t.Errorf("codeForStatus(%d) = %q, want %q", status, got, want)
		}
	}
}

// --- list tools (GET, no dry-run) ---

func TestListAuthorities(t *testing.T) {
	rec := &record{}
	s := testServer(t, 200, envelope(`{"current":1,"last":1,"items":[{"id":"auth_1"}]}`), rec)
	res, out, err := s.listAuthorities(ctx(), nil, ListAuthoritiesInput{Cursor: "c2", Limit: 5})
	if err != nil || res != nil {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if !out.OK {
		t.Fatal("want OK")
	}
	if rec.method != http.MethodGet || rec.path != "/v1/teams/team_1/authorities" {
		t.Fatalf("unexpected request %s %s", rec.method, rec.path)
	}
	if !strings.Contains(rec.query, "cursor=c2") || !strings.Contains(rec.query, "limit=5") {
		t.Fatalf("missing cursor params: %q", rec.query)
	}
}

func TestListEnrollmentsDevicesTokens(t *testing.T) {
	s := testServer(t, 200, envelope(`{"current":1,"last":1,"items":[]}`), nil)
	if _, out, _ := s.listEnrollments(ctx(), nil, ListEnrollmentsInput{}); !out.OK {
		t.Error("enrollments not ok")
	}
	if _, out, _ := s.listDevices(ctx(), nil, ListDevicesInput{}); !out.OK {
		t.Error("devices not ok")
	}
	if _, out, _ := s.listDevices(ctx(), nil, ListDevicesInput{ScopeID: "sco_1"}); !out.OK {
		t.Error("scope devices not ok")
	}
	if _, out, _ := s.listAPITokens(ctx(), nil, ListAPITokensInput{}); !out.OK {
		t.Error("tokens not ok")
	}
}

func TestListScopes(t *testing.T) {
	rec := &record{}
	s := testServer(t, 200, envelope(`{"current":1,"last":1,"items":[{"id":"sco_1","zone":"de-fra-a"}]}`), rec)
	_, out, err := s.listScopes(ctx(), nil, ListScopesInput{Cursor: "c2", Limit: 5})
	if err != nil || !out.OK {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if rec.method != http.MethodGet || rec.path != "/v1/teams/team_1/scopes" {
		t.Fatalf("unexpected request %s %s", rec.method, rec.path)
	}
	if !strings.Contains(rec.query, "cursor=c2") || !strings.Contains(rec.query, "limit=5") {
		t.Fatalf("missing cursor params: %q", rec.query)
	}
}

func TestGetScope(t *testing.T) {
	rec := &record{}
	s := testServer(t, 200, envelope(`{"id":"sco_1","name":"edge"}`), rec)
	_, out, err := s.getScope(ctx(), nil, GetScopeInput{ScopeID: "sco_1"})
	if err != nil || !out.OK {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if rec.path != "/v1/teams/team_1/scopes/sco_1" {
		t.Fatalf("path = %q", rec.path)
	}
}

func TestCreateChildScope(t *testing.T) {
	rec := &record{}
	s := testServer(t, 201, envelope(`{"id":"sco_2","parentId":"sco_1","zone":"de-fra-a"}`), rec)
	_, out, err := s.createScope(ctx(), nil, CreateScopeInput{ParentID: "sco_1"})
	if err != nil || !out.OK {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if rec.method != http.MethodPost || rec.path != "/v1/teams/team_1/scopes" {
		t.Fatalf("unexpected request %s %s", rec.method, rec.path)
	}
	if !strings.Contains(rec.body, `"parentId":"sco_1"`) || strings.Contains(rec.body, `"zone"`) {
		t.Fatalf("body = %s", rec.body)
	}
}

// TestListScopeDevices proves list_scope_devices reads the scope's subtree
// route, not the flat device filter that stops at the scope itself.
func TestListScopeDevices(t *testing.T) {
	rec := &record{}
	s := testServer(t, 200, envelope(`{"items":[{"id":"dev_1","scopeId":"sco_1"},{"id":"dev_2","scopeId":"sco_2"}],"nextCursor":null}`), rec)
	_, out, err := s.listScopeDevices(ctx(), nil, ListScopeDevicesInput{ScopeID: "sco_1", Cursor: "c2", Limit: 5})
	if err != nil || !out.OK {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if rec.method != http.MethodGet || rec.path != "/v1/teams/team_1/scopes/sco_1/devices" {
		t.Fatalf("unexpected request %s %s", rec.method, rec.path)
	}
	if !strings.Contains(rec.query, "cursor=c2") || !strings.Contains(rec.query, "limit=5") {
		t.Fatalf("missing cursor params: %q", rec.query)
	}
	page, ok := out.Data.(operator.Page[operator.Device])
	if !ok || len(page.Items) != 2 || page.Items[1].ScopeID != "sco_2" {
		t.Fatalf("subtree devices not returned: %+v", out.Data)
	}
}

func TestListCredentialsAndGetDevice(t *testing.T) {
	rec := &record{}
	s := testServer(t, 200, envelope(`{"items":[{"id":"cred_1"}],"nextCursor":null}`), rec)
	if _, out, _ := s.listCredentials(ctx(), nil, ListCredentialsInput{DeviceID: "dev_1"}); !out.OK {
		t.Error("credentials not ok")
	}
	if !strings.Contains(rec.path, "dev_1") {
		t.Fatalf("device id not in path: %s", rec.path)
	}

	s = testServer(t, 200, envelope(`{"id":"dev_1","name":"edge"}`), nil)
	if _, out, _ := s.getDevice(ctx(), nil, GetDeviceInput{DeviceID: "dev_1"}); !out.OK {
		t.Error("get device not ok")
	}
}

// --- mutations (applied) ---

func TestCreateAuthorityApplied(t *testing.T) {
	rec := &record{}
	s := testServer(t, 201, envelope(`{"id":"auth_1","name":"ca"}`), rec)
	res, out, err := s.createAuthority(ctx(), nil, CreateAuthorityInput{Name: "ca", Kind: "platform"})
	if err != nil || res != nil || !out.OK {
		t.Fatalf("res=%v out=%+v err=%v", res, out, err)
	}
	if rec.method != http.MethodPost || rec.path != "/v1/teams/team_1/authorities" {
		t.Fatalf("unexpected %s %s", rec.method, rec.path)
	}
	if !strings.Contains(rec.body, `"name":"ca"`) {
		t.Fatalf("body missing name: %s", rec.body)
	}
}

func TestCreateAuthorityDefaultsToPlatform(t *testing.T) {
	rec := &record{}
	s := testServer(t, 201, envelope(`{"id":"auth_1","name":"ca","kind":"platform"}`), rec)
	res, out, err := s.createAuthority(ctx(), nil, CreateAuthorityInput{Name: "ca"})
	if err != nil || res != nil || !out.OK {
		t.Fatalf("res=%v out=%+v err=%v", res, out, err)
	}
	if !strings.Contains(rec.body, `"kind":"platform"`) {
		t.Fatalf("body missing platform kind: %s", rec.body)
	}
	if strings.Contains(rec.body, "certificatePem") {
		t.Fatalf("body carries a certificate: %s", rec.body)
	}
}

func TestMutationsApplied(t *testing.T) {
	s := testServer(t, 200, envelope(`{"id":"x"}`), nil)
	checks := []struct {
		name string
		fn   func() Result
	}{
		{"create_enrollment", func() Result {
			_, o, _ := s.createEnrollment(ctx(), nil, CreateEnrollmentInput{ScopeID: "sco_1"})
			return o
		}},
		{"revoke_enrollment", func() Result {
			_, o, _ := s.revokeEnrollment(ctx(), nil, RevokeEnrollmentInput{EnrollmentID: "en_1"})
			return o
		}},
		{"revoke_authority", func() Result {
			_, o, _ := s.revokeAuthority(ctx(), nil, RevokeAuthorityInput{AuthorityID: "auth_1"})
			return o
		}},
		{"mint_credential", func() Result {
			_, o, _ := s.mintCredential(ctx(), nil, MintCredentialInput{DeviceID: "dev_1"})
			return o
		}},
		{"issue_cert", func() Result {
			_, o, _ := s.issueCert(ctx(), nil, IssueCertInput{DeviceID: "dev_1", CSRPEM: "pem"})
			return o
		}},
		{"rotate_credential", func() Result {
			_, o, _ := s.rotateCredential(ctx(), nil, RotateCredentialInput{DeviceID: "dev_1", CredentialID: "cred_1", Revoke: true})
			return o
		}},
		{"revoke_credential", func() Result {
			_, o, _ := s.revokeCredential(ctx(), nil, RevokeCredentialInput{DeviceID: "dev_1", CredentialID: "cred_1"})
			return o
		}},
		{"create_device", func() Result {
			_, o, _ := s.createDevice(ctx(), nil, CreateDeviceInput{ScopeID: "sco_1"})
			return o
		}},
		{"update_device", func() Result {
			_, o, _ := s.updateDevice(ctx(), nil, UpdateDeviceInput{DeviceID: "dev_1", Name: "n"})
			return o
		}},
		{"delete_device", func() Result {
			_, o, _ := s.deleteDevice(ctx(), nil, DeleteDeviceInput{DeviceID: "dev_1"})
			return o
		}},
		{"create_scope", func() Result {
			_, o, _ := s.createScope(ctx(), nil, CreateScopeInput{Zone: "de-fra-a"})
			return o
		}},
		{"update_scope", func() Result {
			_, o, _ := s.updateScope(ctx(), nil, UpdateScopeInput{ScopeID: "sco_1", Name: "hall"})
			return o
		}},
		{"delete_scope", func() Result {
			_, o, _ := s.deleteScope(ctx(), nil, DeleteScopeInput{ScopeID: "sco_1"})
			return o
		}},
		{"revoke_api_token", func() Result {
			_, o, _ := s.revokeAPIToken(ctx(), nil, RevokeAPITokenInput{TokenID: "tok_1"})
			return o
		}},
	}
	for _, c := range checks {
		if out := c.fn(); !out.OK {
			t.Errorf("%s: want OK, got %+v", c.name, out)
		}
	}
}

// --- dry-run ---

func TestDryRunReportsPlannedAction(t *testing.T) {
	rec := &record{}
	s := testServer(t, 200, envelope(`{}`), rec)
	_, out, err := s.createDevice(ctx(), nil, CreateDeviceInput{ScopeID: "sco_1", DryRun: true})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if !out.OK || !out.DryRun || out.Action == nil {
		t.Fatalf("want dry-run success with action, got %+v", out)
	}
	if out.Action.Method != http.MethodPost {
		t.Fatalf("want POST action, got %s", out.Action.Method)
	}
	if rec.method != "" {
		t.Fatalf("dry-run must not send a request, sent %s", rec.method)
	}
}

// --- error classification ---

func TestErrorClassification(t *testing.T) {
	cases := map[int]string{403: codeAuth, 404: codeNotFound, 409: codeConflict, 429: codeRateLimited, 500: codeAPI}
	for status, want := range cases {
		s := testServer(t, status, `{"message":"boom"}`, nil)
		res, out, err := s.getDevice(ctx(), nil, GetDeviceInput{DeviceID: "dev_1"})
		if err != nil {
			t.Fatalf("status %d: unexpected go error %v", status, err)
		}
		if out.OK || out.Code != want {
			t.Fatalf("status %d: want code %q, got %+v", status, want, out)
		}
		if res == nil || !res.IsError {
			t.Fatalf("status %d: want IsError result", status)
		}
	}
}

func TestUnavailableCarriesRetryAfter(t *testing.T) {
	s := newServerWith(func(dryRun bool) (*operator.Client, error) {
		rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: 503,
				Body: io.NopCloser(strings.NewReader(
					`{"message":"service temporarily unavailable","code":"backend_unavailable"}`)),
				Header: http.Header{
					"Content-Type": []string{"application/json"},
					"Retry-After":  []string{"5"},
				},
			}, nil
		})
		return operator.New(tok,
			operator.WithDryRun(dryRun),
			operator.WithHTTPClient(&http.Client{Transport: rt}),
			operator.WithTeam("team_1"),
		)
	})
	_, out, err := s.getDevice(ctx(), nil, GetDeviceInput{DeviceID: "dev_1"})
	if err != nil {
		t.Fatalf("unexpected go error %v", err)
	}
	if out.OK || out.Code != codeUnavailable || out.RetryAfterSeconds != 5 {
		t.Fatalf("want unavailable with retryAfterSeconds 5, got %+v", out)
	}
}

func TestOutputMarshalsCleanly(t *testing.T) {
	s := testServer(t, 200, envelope(`{"id":"dev_1"}`), nil)
	_, out, _ := s.getDevice(ctx(), nil, GetDeviceInput{DeviceID: "dev_1"})
	if _, err := json.Marshal(out); err != nil {
		t.Fatalf("result did not marshal: %v", err)
	}
}

// handlerCall names one handler invocation so the branch-coverage tests can run
// every tool against a shared server.
type handlerCall struct {
	name string
	fn   func() (*mcp.CallToolResult, Result, error)
}

func allHandlers(s *Server) []handlerCall {
	return []handlerCall{
		{"list_authorities", func() (*mcp.CallToolResult, Result, error) {
			return s.listAuthorities(ctx(), nil, ListAuthoritiesInput{})
		}},
		{"create_authority", func() (*mcp.CallToolResult, Result, error) {
			return s.createAuthority(ctx(), nil, CreateAuthorityInput{Name: "ca", Kind: "platform"})
		}},
		{"revoke_authority", func() (*mcp.CallToolResult, Result, error) {
			return s.revokeAuthority(ctx(), nil, RevokeAuthorityInput{AuthorityID: "auth_1"})
		}},
		{"list_enrollments", func() (*mcp.CallToolResult, Result, error) {
			return s.listEnrollments(ctx(), nil, ListEnrollmentsInput{})
		}},
		{"create_enrollment", func() (*mcp.CallToolResult, Result, error) {
			return s.createEnrollment(ctx(), nil, CreateEnrollmentInput{ScopeID: "sco_1"})
		}},
		{"revoke_enrollment", func() (*mcp.CallToolResult, Result, error) {
			return s.revokeEnrollment(ctx(), nil, RevokeEnrollmentInput{EnrollmentID: "en_1"})
		}},
		{"list_credentials", func() (*mcp.CallToolResult, Result, error) {
			return s.listCredentials(ctx(), nil, ListCredentialsInput{DeviceID: "dev_1"})
		}},
		{"mint_credential", func() (*mcp.CallToolResult, Result, error) {
			return s.mintCredential(ctx(), nil, MintCredentialInput{DeviceID: "dev_1"})
		}},
		{"issue_cert", func() (*mcp.CallToolResult, Result, error) {
			return s.issueCert(ctx(), nil, IssueCertInput{DeviceID: "dev_1", CSRPEM: "pem"})
		}},
		{"rotate_credential", func() (*mcp.CallToolResult, Result, error) {
			return s.rotateCredential(ctx(), nil, RotateCredentialInput{DeviceID: "dev_1", CredentialID: "cred_1"})
		}},
		{"revoke_credential", func() (*mcp.CallToolResult, Result, error) {
			return s.revokeCredential(ctx(), nil, RevokeCredentialInput{DeviceID: "dev_1", CredentialID: "cred_1"})
		}},
		{"list_devices", func() (*mcp.CallToolResult, Result, error) {
			return s.listDevices(ctx(), nil, ListDevicesInput{})
		}},
		{"list_scope_devices", func() (*mcp.CallToolResult, Result, error) {
			return s.listScopeDevices(ctx(), nil, ListScopeDevicesInput{ScopeID: "sco_1"})
		}},
		{"get_device", func() (*mcp.CallToolResult, Result, error) {
			return s.getDevice(ctx(), nil, GetDeviceInput{DeviceID: "dev_1"})
		}},
		{"create_device", func() (*mcp.CallToolResult, Result, error) {
			return s.createDevice(ctx(), nil, CreateDeviceInput{ScopeID: "sco_1"})
		}},
		{"update_device", func() (*mcp.CallToolResult, Result, error) {
			return s.updateDevice(ctx(), nil, UpdateDeviceInput{DeviceID: "dev_1", Name: "n"})
		}},
		{"delete_device", func() (*mcp.CallToolResult, Result, error) {
			return s.deleteDevice(ctx(), nil, DeleteDeviceInput{DeviceID: "dev_1"})
		}},
		{"list_scopes", func() (*mcp.CallToolResult, Result, error) {
			return s.listScopes(ctx(), nil, ListScopesInput{})
		}},
		{"get_scope", func() (*mcp.CallToolResult, Result, error) {
			return s.getScope(ctx(), nil, GetScopeInput{ScopeID: "sco_1"})
		}},
		{"create_scope", func() (*mcp.CallToolResult, Result, error) {
			return s.createScope(ctx(), nil, CreateScopeInput{Zone: "de-fra-a"})
		}},
		{"update_scope", func() (*mcp.CallToolResult, Result, error) {
			return s.updateScope(ctx(), nil, UpdateScopeInput{ScopeID: "sco_1", Name: "hall"})
		}},
		{"delete_scope", func() (*mcp.CallToolResult, Result, error) {
			return s.deleteScope(ctx(), nil, DeleteScopeInput{ScopeID: "sco_1"})
		}},
		{"list_api_tokens", func() (*mcp.CallToolResult, Result, error) {
			return s.listAPITokens(ctx(), nil, ListAPITokensInput{})
		}},
		{"revoke_api_token", func() (*mcp.CallToolResult, Result, error) {
			return s.revokeAPIToken(ctx(), nil, RevokeAPITokenInput{TokenID: "tok_1"})
		}},
		{"list_zones", func() (*mcp.CallToolResult, Result, error) {
			return s.listZones(ctx(), nil, ListZonesInput{})
		}},
	}
}

// TestFactoryErrorFailsEveryTool covers the client-construction failure branch
// in every handler.
func TestFactoryErrorFailsEveryTool(t *testing.T) {
	boom := errors.New("client unavailable")
	s := newServerWith(func(bool) (*operator.Client, error) { return nil, boom })
	for _, h := range allHandlers(s) {
		res, out, err := h.fn()
		if err != nil {
			t.Errorf("%s: unexpected go error %v", h.name, err)
		}
		if out.OK || out.Code != codeError {
			t.Errorf("%s: want code %q, got %+v", h.name, codeError, out)
		}
		if res == nil || !res.IsError {
			t.Errorf("%s: want IsError result", h.name)
		}
	}
}

// TestAPIErrorFailsEveryTool covers the API-call failure branch in every
// handler.
func TestAPIErrorFailsEveryTool(t *testing.T) {
	s := testServer(t, 500, `{"message":"boom"}`, nil)
	for _, h := range allHandlers(s) {
		res, out, err := h.fn()
		if err != nil {
			t.Errorf("%s: unexpected go error %v", h.name, err)
		}
		if out.OK || out.Code != codeAPI {
			t.Errorf("%s: want code %q, got %+v", h.name, codeAPI, out)
		}
		if res == nil || !res.IsError {
			t.Errorf("%s: want IsError result", h.name)
		}
	}
}

// connect wires a client session to the server over an in-memory transport and
// returns it; the session is closed at test cleanup.
func connect(t *testing.T, s *Server) *mcp.ClientSession {
	t.Helper()
	serverT, clientT := mcp.NewInMemoryTransports()
	srv := s.MCPServer("test")
	if _, err := srv.Connect(ctx(), serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	session, err := client.Connect(ctx(), clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// TestNewProtocolNegotiation proves the stateless 2026-07-28 revision works
// end to end against the tool envelope contract: version negotiation, tool
// listing, and success, dry-run, and coded-failure call paths.
func TestNewProtocolNegotiation(t *testing.T) {
	t.Run("success and dry-run", func(t *testing.T) {
		rec := &record{}
		session := connect(t, testServer(t, 200, envelope(`{"id":"dev_1"}`), rec))
		if got := session.InitializeResult().ProtocolVersion; got != "2026-07-28" {
			t.Fatalf("negotiated protocol %q, want 2026-07-28", got)
		}
		listed, err := session.ListTools(ctx(), nil)
		if err != nil || len(listed.Tools) == 0 {
			t.Fatalf("tools/list: %d tools, err=%v", len(listed.Tools), err)
		}

		call, err := session.CallTool(ctx(), &mcp.CallToolParams{
			Name:      "get_device",
			Arguments: map[string]any{"deviceId": "dev_1"},
		})
		if err != nil || call.IsError {
			t.Fatalf("get_device: err=%v isError=%v", err, call.IsError)
		}
		if rec.method != http.MethodGet || rec.path != "/v1/teams/team_1/devices/dev_1" {
			t.Fatalf("unexpected request %s %s", rec.method, rec.path)
		}

		dry, err := session.CallTool(ctx(), &mcp.CallToolParams{
			Name:      "create_device",
			Arguments: map[string]any{"scopeId": "sco_1", "dryRun": true},
		})
		if err != nil || dry.IsError {
			t.Fatalf("create_device dry-run: err=%v isError=%v", err, dry.IsError)
		}
		if rec.method != http.MethodGet {
			t.Fatalf("dry-run must not send a mutation, sent %s %s", rec.method, rec.path)
		}
	})

	t.Run("coded failure", func(t *testing.T) {
		session := connect(t, testServer(t, 404, `{"message":"gone"}`, nil))
		call, err := session.CallTool(ctx(), &mcp.CallToolParams{
			Name:      "get_device",
			Arguments: map[string]any{"deviceId": "dev_1"},
		})
		if err != nil {
			t.Fatalf("coded failures must not surface as protocol errors: %v", err)
		}
		if !call.IsError {
			t.Fatal("want IsError result for a 404")
		}
	})
}
