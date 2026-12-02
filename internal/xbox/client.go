package xbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

var ErrNotSignedIn = errors.New("not signed in to Xbox: use Sign in on the tray menu")

var ErrConsoleUnreachable = errors.New(wnsAdvice)

type TokenSource interface {
	AccessToken(ctx context.Context, interactive bool) (string, error)
}

type PowerCommand string

const (
	WakeUp  PowerCommand = "WakeUp"
	TurnOff PowerCommand = "TurnOff"
)

type Console struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PowerState string `json:"powerState"`
}

type Endpoints struct {
	UserAuthenticate string
	XSTSAuthorize    string
	ConsoleList      string
	Commands         string
}

var LiveEndpoints = Endpoints{
	UserAuthenticate: "https://user.auth.xboxlive.com/user/authenticate",
	XSTSAuthorize:    "https://xsts.auth.xboxlive.com/xsts/authorize",
	ConsoleList:      "https://xccs.xboxlive.com/lists/devices?queryCurrentDevice=false&includeStorageDevices=true",
	Commands:         "https://xccs.xboxlive.com/commands",
}

const (
	headerAuthorization  = "Authorization"
	headerContract       = "x-xbl-contract-version"
	headerSkillPlatform  = "skillplatform"
	headerContentType    = "Content-Type"
	headerAccept         = "Accept"
	jsonContentType      = "application/json"
	remoteManagement     = "RemoteManagement"
	userAuthContract     = "1"
	consoleListContract  = "2"
	commandContract      = "4"
	userRelyingParty     = "http://auth.xboxlive.com"
	xboxLiveRelyingParty = "http://xboxlive.com"
	tokenTypeJWT         = "JWT"
	rpsAuthMethod        = "RPS"
	userSiteName         = "user.auth.xboxlive.com"
	rpsTicketPrefix      = "d="
	retailSandbox        = "RETAIL"
	commandDestination   = "Xbox"
	powerCommandType     = "Power"
	smartGlassSource     = "com.microsoft.smartglass"
	authorizationFormat  = "XBL3.0 x=%s;%s"
	refreshMargin        = 5 * time.Minute
	maxErrorBody         = 512
)

type Client struct {
	HTTP      *http.Client
	Tokens    TokenSource
	Endpoints Endpoints
	Now       func() time.Time

	mu            sync.Mutex
	authorization string
	notAfter      time.Time
}

func NewClient(httpClient *http.Client, tokens TokenSource) *Client {
	return &Client{HTTP: httpClient, Tokens: tokens, Endpoints: LiveEndpoints, Now: time.Now}
}

type userAuthProperties struct {
	AuthMethod string `json:"AuthMethod"`
	SiteName   string `json:"SiteName"`
	RpsTicket  string `json:"RpsTicket"`
}

type xstsProperties struct {
	SandboxID  string   `json:"SandboxId"`
	UserTokens []string `json:"UserTokens"`
}

type tokenRequest[P any] struct {
	RelyingParty string `json:"RelyingParty"`
	TokenType    string `json:"TokenType"`
	Properties   P      `json:"Properties"`
}

type tokenResponse struct {
	Token         string    `json:"Token"`
	NotAfter      time.Time `json:"NotAfter"`
	DisplayClaims struct {
		Xui []struct {
			UserHash string `json:"uhs"`
		} `json:"xui"`
	} `json:"DisplayClaims"`
}

type consoleList struct {
	Result []Console `json:"result"`
}

type commandParameters struct{}

type powerRequest struct {
	Destination  string              `json:"destination"`
	Type         string              `json:"type"`
	Command      PowerCommand        `json:"command"`
	SessionID    string              `json:"sessionId"`
	SourceID     string              `json:"sourceId"`
	Parameters   []commandParameters `json:"parameters"`
	LinkedXboxID string              `json:"linkedXboxId"`
}

type commandResponse struct {
	Status struct {
		ErrorCode    string `json:"errorCode"`
		ErrorMessage string `json:"errorMessage"`
	} `json:"status"`
}

const (
	commandOK = "OK"
	errorWNS  = "ErrorCallingWNS"
	wnsAdvice = "the Xbox is not listening for remote commands: set Settings > General > Power options to Sleep (not Shutdown), keep remote features on, then restart it"
)

func (c *Client) SignIn(ctx context.Context) ([]Console, error) {
	c.Forget()
	if _, err := c.authorize(ctx, true); err != nil {
		return nil, err
	}
	return c.Consoles(ctx)
}

func (c *Client) Forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.authorization = ""
}

func (c *Client) Consoles(ctx context.Context) ([]Console, error) {
	var list consoleList
	if err := c.call(ctx, http.MethodGet, c.Endpoints.ConsoleList, consoleListContract, nil, &list); err != nil {
		return nil, err
	}
	return list.Result, nil
}

func (c *Client) SendPower(ctx context.Context, consoleID string, command PowerCommand) error {
	body := powerRequest{
		Destination:  commandDestination,
		Type:         powerCommandType,
		Command:      command,
		SessionID:    rand.Text(),
		SourceID:     smartGlassSource,
		Parameters:   []commandParameters{{}},
		LinkedXboxID: consoleID,
	}
	var response commandResponse
	if err := c.call(ctx, http.MethodPost, c.Endpoints.Commands, commandContract, body, &response); err != nil {
		return err
	}
	switch code := response.Status.ErrorCode; code {
	case commandOK:
		return nil
	case errorWNS:
		return fmt.Errorf("%s: %s: %w", code, response.Status.ErrorMessage, ErrConsoleUnreachable)
	default:
		return fmt.Errorf("the console refused the command: %s %s", code, response.Status.ErrorMessage)
	}
}

func (c *Client) call(ctx context.Context, method, url, contract string, body, into any) error {
	authorization, err := c.authorize(ctx, false)
	if err != nil {
		return err
	}
	headers := map[string]string{
		headerAuthorization: authorization,
		headerContract:      contract,
		headerSkillPlatform: remoteManagement,
	}
	return c.send(ctx, method, url, headers, body, into)
}

func (c *Client) authorize(ctx context.Context, interactive bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.authorization != "" && c.notAfter.Add(-refreshMargin).After(c.Now()) {
		return c.authorization, nil
	}

	microsoftToken, err := c.Tokens.AccessToken(ctx, interactive)
	if err != nil {
		return "", err
	}

	contract := map[string]string{headerContract: userAuthContract}
	var user tokenResponse
	userRequest := tokenRequest[userAuthProperties]{
		RelyingParty: userRelyingParty,
		TokenType:    tokenTypeJWT,
		Properties:   userAuthProperties{AuthMethod: rpsAuthMethod, SiteName: userSiteName, RpsTicket: rpsTicketPrefix + microsoftToken},
	}
	if err := c.send(ctx, http.MethodPost, c.Endpoints.UserAuthenticate, contract, userRequest, &user); err != nil {
		return "", err
	}

	var xsts tokenResponse
	xstsRequest := tokenRequest[xstsProperties]{
		RelyingParty: xboxLiveRelyingParty,
		TokenType:    tokenTypeJWT,
		Properties:   xstsProperties{SandboxID: retailSandbox, UserTokens: []string{user.Token}},
	}
	if err := c.send(ctx, http.MethodPost, c.Endpoints.XSTSAuthorize, contract, xstsRequest, &xsts); err != nil {
		return "", err
	}
	if len(xsts.DisplayClaims.Xui) == 0 || xsts.Token == "" {
		return "", errors.New("xsts returned no token or user hash")
	}

	c.authorization = fmt.Sprintf(authorizationFormat, xsts.DisplayClaims.Xui[0].UserHash, xsts.Token)
	c.notAfter = xsts.NotAfter
	return c.authorization, nil
}

func (c *Client) send(ctx context.Context, method, url string, headers map[string]string, body, into any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return err
	}
	request.Header.Set(headerAccept, jsonContentType)
	if body != nil {
		request.Header.Set(headerContentType, jsonContentType)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}

	response, err := c.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBody))
		return fmt.Errorf("%s %s: %s %s", method, request.URL.Host, response.Status, bytes.TrimSpace(detail))
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(into)
}
