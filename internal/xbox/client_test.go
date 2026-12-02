package xbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

type fakeTokens struct {
	token    string
	err      error
	requests []bool
}

func (f *fakeTokens) AccessToken(_ context.Context, interactive bool) (string, error) {
	f.requests = append(f.requests, interactive)
	return f.token, f.err
}

type recorded struct {
	path    string
	headers http.Header
	body    map[string]any
}

type fakeXboxLive struct {
	mu            sync.Mutex
	sent          []recorded
	expiry        time.Time
	commandCode   int
	commandStatus string
}

func (f *fakeXboxLive) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	f.mu.Lock()
	f.sent = append(f.sent, recorded{path: r.URL.Path, headers: r.Header.Clone(), body: body})
	f.mu.Unlock()

	expiry := f.expiry.Format(time.RFC3339)
	switch r.URL.Path {
	case "/user":
		fmt.Fprintf(w, `{"Token":"user-token","NotAfter":%q,"DisplayClaims":{"xui":[{"uhs":"111"}]}}`, expiry)
	case "/xsts":
		fmt.Fprintf(w, `{"Token":"xsts-token","NotAfter":%q,"DisplayClaims":{"xui":[{"uhs":"222"}]}}`, expiry)
	case "/devices":
		fmt.Fprint(w, `{"result":[{"id":"F4000ABC","name":"Living Room","powerState":"ConnectedStandby"}]}`)
	case "/commands":
		if f.commandCode != 0 {
			w.WriteHeader(f.commandCode)
		}
		status := f.commandStatus
		if status == "" {
			status = "OK"
		}
		fmt.Fprintf(w, `{"status":{"errorCode":%q,"errorMessage":"Send command failed"}}`, status)
	}
}

func newClient(t *testing.T, tokens TokenSource, expiry time.Time) (*Client, *fakeXboxLive, *time.Time) {
	t.Helper()
	fake := &fakeXboxLive{expiry: expiry}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	clock := now
	client := NewClient(server.Client(), tokens)
	client.Endpoints = Endpoints{
		UserAuthenticate: server.URL + "/user",
		XSTSAuthorize:    server.URL + "/xsts",
		ConsoleList:      server.URL + "/devices",
		Commands:         server.URL + "/commands",
	}
	client.Now = func() time.Time { return clock }
	return client, fake, &clock
}

func TestExchangesTheMicrosoftTokenAndAuthorizesTheCommand(t *testing.T) {
	client, fake, _ := newClient(t, &fakeTokens{token: "ms-token"}, now.Add(16*time.Hour))

	if err := client.SendPower(context.Background(), "F4000ABC", WakeUp); err != nil {
		t.Fatal(err)
	}

	if len(fake.sent) != 3 {
		t.Fatalf("sent %d requests", len(fake.sent))
	}
	user := fake.sent[0].body
	if user["RelyingParty"] != "http://auth.xboxlive.com" || user["Properties"].(map[string]any)["RpsTicket"] != "d=ms-token" {
		t.Errorf("user request %v", user)
	}
	xsts := fake.sent[1].body["Properties"].(map[string]any)
	if xsts["SandboxId"] != "RETAIL" || xsts["UserTokens"].([]any)[0] != "user-token" {
		t.Errorf("xsts request %v", xsts)
	}

	command := fake.sent[2]
	if got := command.headers.Get("Authorization"); got != "XBL3.0 x=222;xsts-token" {
		t.Errorf("authorization %q", got)
	}
	if command.headers.Get("x-xbl-contract-version") != "4" || command.headers.Get("skillplatform") != "RemoteManagement" {
		t.Errorf("headers %v", command.headers)
	}
	body := command.body
	if body["type"] != "Power" || body["command"] != "WakeUp" || body["linkedXboxId"] != "F4000ABC" ||
		body["destination"] != "Xbox" || body["sourceId"] != "com.microsoft.smartglass" || body["sessionId"] == "" {
		t.Errorf("command %v", body)
	}
	if params := body["parameters"].([]any); len(params) != 1 {
		t.Errorf("parameters %v", params)
	}
}

func TestReusesAFreshAuthorization(t *testing.T) {
	tokens := &fakeTokens{token: "ms-token"}
	client, fake, _ := newClient(t, tokens, now.Add(16*time.Hour))

	_ = client.SendPower(context.Background(), "F4000ABC", WakeUp)
	_ = client.SendPower(context.Background(), "F4000ABC", TurnOff)

	if len(tokens.requests) != 1 || len(fake.sent) != 4 {
		t.Fatalf("token requests %d, sent %d", len(tokens.requests), len(fake.sent))
	}
}

func TestRenewsAnAuthorizationNearExpiry(t *testing.T) {
	tokens := &fakeTokens{token: "ms-token"}
	client, _, clock := newClient(t, tokens, now.Add(30*time.Minute))

	_ = client.SendPower(context.Background(), "F4000ABC", WakeUp)
	*clock = now.Add(26 * time.Minute)
	_ = client.SendPower(context.Background(), "F4000ABC", TurnOff)

	if len(tokens.requests) != 2 {
		t.Fatalf("token requests %d", len(tokens.requests))
	}
}

func TestListsConsoles(t *testing.T) {
	client, _, _ := newClient(t, &fakeTokens{token: "ms-token"}, now.Add(time.Hour))

	consoles, err := client.Consoles(context.Background())

	if err != nil || len(consoles) != 1 || consoles[0] != (Console{ID: "F4000ABC", Name: "Living Room", PowerState: "ConnectedStandby"}) {
		t.Fatalf("%v %v", consoles, err)
	}
}

func TestRefusesWithoutAnAccount(t *testing.T) {
	tokens := &fakeTokens{err: ErrNotSignedIn}
	client, fake, _ := newClient(t, tokens, now.Add(time.Hour))

	_, err := client.Consoles(context.Background())

	if !errors.Is(err, ErrNotSignedIn) || len(fake.sent) != 0 || tokens.requests[0] {
		t.Fatalf("err %v, sent %d, requests %v", err, len(fake.sent), tokens.requests)
	}
}

func TestSignInIsInteractive(t *testing.T) {
	tokens := &fakeTokens{token: "ms-token"}
	client, _, _ := newClient(t, tokens, now.Add(time.Hour))

	if _, err := client.SignIn(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(tokens.requests) != 1 || !tokens.requests[0] {
		t.Fatalf("requests %v", tokens.requests)
	}
}

func TestSurfacesARejectedCommand(t *testing.T) {
	client, fake, _ := newClient(t, &fakeTokens{token: "ms-token"}, now.Add(time.Hour))
	fake.commandCode = http.StatusForbidden

	err := client.SendPower(context.Background(), "F4000ABC", TurnOff)

	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err %v", err)
	}
}

func TestSurfacesACommandTheConsoleNeverGot(t *testing.T) {
	client, fake, _ := newClient(t, &fakeTokens{token: "ms-token"}, now.Add(time.Hour))
	fake.commandStatus = "ErrorCallingWNS"

	err := client.SendPower(context.Background(), "F4000ABC", WakeUp)

	if !errors.Is(err, ErrConsoleUnreachable) || !strings.Contains(err.Error(), "ErrorCallingWNS") || !strings.Contains(err.Error(), "Power options to Sleep") {
		t.Fatalf("err %v", err)
	}
}
