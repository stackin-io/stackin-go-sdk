package stackin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	oauthTokenPath = "/oauth/token"
	oauthSkew      = 60 * time.Second
)

// TokenPair is the access and refresh token an OAuth refresh produced.
// Printing it never shows either token.
type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
}

func (TokenPair) String() string   { return "TokenPair(<redacted>)" }
func (TokenPair) GoString() string { return "TokenPair(<redacted>)" }

// RefreshLock serializes the token refresh. The default is an in-process
// mutex; pass a lock that spans processes with WithOAuthLock when several
// processes share one refresh token.
type RefreshLock interface {
	Acquire()
	Release()
}

type processLock struct {
	mu sync.Mutex
}

func (l *processLock) Acquire() { l.mu.Lock() }
func (l *processLock) Release() { l.mu.Unlock() }

// OAuth is a refreshable credential: the client id and refresh token of a
// public OAuth2 client. AccessToken returns the current access token and
// renews it when fewer than 60 seconds remain. Printing it never shows a
// token.
type OAuth struct {
	ClientID string

	mu           sync.Mutex
	accessToken  string
	refreshToken string
	expiresAt    time.Time
	baseURL      string
	onRefresh    func(TokenPair)
	lock         RefreshLock
	httpClient   *http.Client
	now          func() time.Time
}

// OAuthOption configures an OAuth credential.
type OAuthOption func(*OAuth)

// WithOAuthAccessToken seeds the access token the credential already holds.
func WithOAuthAccessToken(accessToken string) OAuthOption {
	return func(o *OAuth) { o.accessToken = accessToken }
}

// WithOAuthExpiresAt sets when the seeded access token expires. Without it a
// seeded token is used until the API answers 401.
func WithOAuthExpiresAt(expiresAt time.Time) OAuthOption {
	return func(o *OAuth) { o.expiresAt = expiresAt }
}

// WithOAuthBaseURL sets the host of the authorization server. It defaults to
// the host of the client the credential is given to.
func WithOAuthBaseURL(baseURL string) OAuthOption {
	return func(o *OAuth) { o.baseURL = strings.TrimRight(baseURL, "/") }
}

// WithOAuthOnRefresh sets the callback that receives the new token pair after
// every refresh. The refresh token rotates, so persist the pair it carries.
func WithOAuthOnRefresh(onRefresh func(TokenPair)) OAuthOption {
	return func(o *OAuth) { o.onRefresh = onRefresh }
}

// WithOAuthLock replaces the in-process lock that serializes the refresh.
func WithOAuthLock(lock RefreshLock) OAuthOption {
	return func(o *OAuth) { o.lock = lock }
}

func NewOAuth(clientID, refreshToken string, opts ...OAuthOption) *OAuth {
	o := &OAuth{
		ClientID:     clientID,
		refreshToken: refreshToken,
		lock:         &processLock{},
		now:          time.Now,
	}
	for _, opt := range opts {
		opt(o)
	}

	return o
}

func (o *OAuth) String() string   { return "OAuth(<redacted>)" }
func (o *OAuth) GoString() string { return "OAuth(<redacted>)" }

func (o *OAuth) bind(baseURL string, httpClient *http.Client) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.baseURL == "" {
		o.baseURL = baseURL
	}

	if o.httpClient == nil {
		o.httpClient = httpClient
	}
}

func (o *OAuth) fresh() (string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.accessToken == "" {
		return "", false
	}

	if o.expiresAt.IsZero() {
		return o.accessToken, true
	}

	return o.accessToken, o.expiresAt.Sub(o.now()) > oauthSkew
}

// AccessToken returns the current access token, refreshing it first when it
// is missing or expires within 60 seconds.
func (o *OAuth) AccessToken() (string, error) {
	if token, ok := o.fresh(); ok {
		return token, nil
	}

	token, _ := o.fresh()

	if err := o.refresh(token); err != nil {
		return "", err
	}

	return o.current(), nil
}

// Refresh renews the token pair now and hands it to the OnRefresh callback.
func (o *OAuth) Refresh() error {
	return o.refresh(o.current())
}

func (o *OAuth) current() string {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.accessToken
}

func (o *OAuth) refresh(stale string) error {
	o.lock.Acquire()
	defer o.lock.Release()

	o.mu.Lock()
	if o.accessToken != "" && o.accessToken != stale {
		o.mu.Unlock()
		return nil
	}
	refreshToken := o.refreshToken
	o.mu.Unlock()

	pair, err := o.exchange(refreshToken)
	if err != nil {
		return err
	}

	o.mu.Lock()
	o.accessToken = pair.AccessToken
	o.refreshToken = pair.RefreshToken
	o.expiresAt = pair.ExpiresAt
	onRefresh := o.onRefresh
	o.mu.Unlock()

	if onRefresh != nil {
		onRefresh(pair)
	}

	return nil
}

type tokenResponse struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	ExpiresIn    float64 `json:"expires_in"`
	Error        string  `json:"error"`
	Description  string  `json:"error_description"`
}

func (o *OAuth) exchange(refreshToken string) (TokenPair, error) {
	baseURL := o.baseURL
	if baseURL == "" {
		baseURL = resolveBaseURL()
	}

	httpClient := o.httpClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", o.ClientID)

	req, err := http.NewRequest(http.MethodPost, baseURL+oauthTokenPath, strings.NewReader(form.Encode()))
	if err != nil {
		return TokenPair{}, &ConnectionFailedError{Message: "token request could not be built"}
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return TokenPair{}, &ConnectionFailedError{Message: "token request failed: " + redactURLError(err)}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return TokenPair{}, &ConnectionFailedError{Message: "token response could not be read"}
	}

	var parsed tokenResponse

	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &parsed)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := parsed.Description
		if detail == "" {
			detail = parsed.Error
		}

		if detail == "" {
			detail = http.StatusText(resp.StatusCode)
		}

		return TokenPair{}, &APIError{StatusCode: resp.StatusCode, Detail: detail, Code: parsed.Error}
	}

	if parsed.AccessToken == "" {
		return TokenPair{}, &APIError{StatusCode: resp.StatusCode, Detail: "token response without access_token"}
	}

	pair := TokenPair{AccessToken: parsed.AccessToken, RefreshToken: parsed.RefreshToken}

	if pair.RefreshToken == "" {
		pair.RefreshToken = refreshToken
	}

	if parsed.ExpiresIn > 0 {
		pair.ExpiresAt = o.now().Add(time.Duration(parsed.ExpiresIn * float64(time.Second)))
	}

	return pair, nil
}

func redactURLError(err error) string {
	if urlErr, ok := err.(*url.Error); ok {
		return urlErr.Err.Error()
	}

	return err.Error()
}
