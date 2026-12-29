package stackin

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type oauthServer struct {
	*httptest.Server
	tokenCalls atomic.Int32
	apiAuth    []string
	mu         sync.Mutex
	forms      []string
	validToken string
	tokenFail  bool
}

func newOAuthServer(t *testing.T, validToken string) *oauthServer {
	t.Helper()
	s := &oauthServer{validToken: validToken}
	mux := http.NewServeMux()

	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		n := s.tokenCalls.Add(1)
		_ = r.ParseForm()

		s.mu.Lock()
		s.forms = append(s.forms, r.Header.Get("Content-Type")+"|"+r.PostForm.Encode())
		fail := s.tokenFail
		s.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if fail {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh token revoked"}`))
			return
		}

		s.mu.Lock()
		s.validToken = fmt.Sprintf("access-%d", n)
		token := s.validToken
		s.mu.Unlock()

		_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":3600,"refresh_token":"refresh-%d"}`, token, n)
	})

	mux.HandleFunc("/api/v1/me/companies", func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")

		s.mu.Lock()
		s.apiAuth = append(s.apiAuth, auth)
		ok := auth == "Bearer "+s.validToken
		s.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"detail":"invalid token"}`))
			return
		}

		_, _ = w.Write([]byte(`{}`))
	})

	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)

	return s
}

func TestOAuthRefreshesWhenAccessTokenIsMissing(t *testing.T) {
	srv := newOAuthServer(t, "")
	o := NewOAuth("client-1", "refresh-0")

	_, err := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o)).Companies()
	if err != nil {
		t.Fatalf("Companies: %v", err)
	}

	if got := srv.tokenCalls.Load(); got != 1 {
		t.Fatalf("token calls = %d, want 1", got)
	}
	if got := srv.apiAuth[0]; got != "Bearer access-1" {
		t.Errorf("Authorization = %q, want the refreshed token", got)
	}

	form := srv.forms[0]
	for _, want := range []string{"application/x-www-form-urlencoded|", "grant_type=refresh_token", "refresh_token=refresh-0", "client_id=client-1"} {
		if !strings.Contains(form, want) {
			t.Errorf("token request %q lacks %q", form, want)
		}
	}
}

func TestOAuthRefreshesAheadOfExpiry(t *testing.T) {
	srv := newOAuthServer(t, "stale")
	o := NewOAuth("client-1", "refresh-0",
		WithOAuthAccessToken("stale"),
		WithOAuthExpiresAt(time.Now().Add(30*time.Second)),
	)

	if _, err := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o)).Companies(); err != nil {
		t.Fatalf("Companies: %v", err)
	}

	if got := srv.tokenCalls.Load(); got != 1 {
		t.Fatalf("token calls = %d, want 1 (30 s left is under the 60 s margin)", got)
	}
	if got := srv.apiAuth[0]; got != "Bearer access-1" {
		t.Errorf("Authorization = %q, want the refreshed token", got)
	}
}

func TestOAuthKeepsTokenFarFromExpiry(t *testing.T) {
	srv := newOAuthServer(t, "current")
	o := NewOAuth("client-1", "refresh-0",
		WithOAuthAccessToken("current"),
		WithOAuthExpiresAt(time.Now().Add(10*time.Minute)),
	)

	if _, err := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o)).Companies(); err != nil {
		t.Fatalf("Companies: %v", err)
	}

	if got := srv.tokenCalls.Load(); got != 0 {
		t.Fatalf("token calls = %d, want 0", got)
	}
}

func TestOAuthRenewsOnceOn401AndRetriesOnce(t *testing.T) {
	srv := newOAuthServer(t, "rotated-elsewhere")
	o := NewOAuth("client-1", "refresh-0",
		WithOAuthAccessToken("revoked"),
		WithOAuthExpiresAt(time.Now().Add(10*time.Minute)),
	)

	if _, err := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o)).Companies(); err != nil {
		t.Fatalf("Companies: %v", err)
	}

	if got := srv.tokenCalls.Load(); got != 1 {
		t.Errorf("token calls = %d, want 1", got)
	}
	if got := len(srv.apiAuth); got != 2 {
		t.Fatalf("API calls = %d, want 2", got)
	}
	if srv.apiAuth[0] != "Bearer revoked" || srv.apiAuth[1] != "Bearer access-1" {
		t.Errorf("Authorization sequence = %v", srv.apiAuth)
	}
}

func TestOAuthRepeated401IsTheExistingAPIError(t *testing.T) {
	var tokenCalls, apiCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls.Add(1)
		_, _ = w.Write([]byte(`{"access_token":"still-bad","expires_in":3600,"refresh_token":"r2"}`))
	})
	mux.HandleFunc("/api/v1/me/companies", func(w http.ResponseWriter, r *http.Request) {
		apiCalls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"invalid token"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	o := NewOAuth("client-1", "refresh-0")
	_, err := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o)).Companies()

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("err = %v, want *APIError 401", err)
	}
	if got := tokenCalls.Load(); got != 2 {
		t.Errorf("token calls = %d, want 2 (first fetch, one renewal)", got)
	}
	if got := apiCalls.Load(); got != 2 {
		t.Errorf("API calls = %d, want 2 (one retry only)", got)
	}
}

func TestOAuthRotationCallsOnRefreshWithNewPair(t *testing.T) {
	srv := newOAuthServer(t, "")
	var got []TokenPair
	o := NewOAuth("client-1", "refresh-0", WithOAuthOnRefresh(func(p TokenPair) { got = append(got, p) }))

	if _, err := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o)).Companies(); err != nil {
		t.Fatalf("Companies: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("OnRefresh calls = %d, want 1", len(got))
	}
	if got[0].AccessToken != "access-1" || got[0].RefreshToken != "refresh-1" {
		t.Errorf("pair = access %q refresh %q", got[0].AccessToken, got[0].RefreshToken)
	}
	if time.Until(got[0].ExpiresAt) < 59*time.Minute {
		t.Errorf("ExpiresAt = %v, want about an hour ahead", got[0].ExpiresAt)
	}

	if err := o.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if srv.forms[1] == "" || !strings.Contains(srv.forms[1], "refresh_token=refresh-1") {
		t.Errorf("second exchange %q must present the rotated refresh token", srv.forms[1])
	}
}

type countingLock struct {
	mu       sync.Mutex
	acquired atomic.Int32
}

func (l *countingLock) Acquire() { l.acquired.Add(1); l.mu.Lock() }
func (l *countingLock) Release() { l.mu.Unlock() }

func TestOAuthConcurrentRefreshIsSerializedByTheLock(t *testing.T) {
	srv := newOAuthServer(t, "")
	lock := &countingLock{}
	o := NewOAuth("client-1", "refresh-0", WithOAuthLock(lock))
	inv := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o))

	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := inv.Companies()
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("Companies: %v", err)
		}
	}
	if got := srv.tokenCalls.Load(); got != 1 {
		t.Errorf("token calls = %d, want 1", got)
	}
	if lock.acquired.Load() == 0 {
		t.Error("the injected lock was never used")
	}
}

func TestOAuthRefreshFailureIsAPIErrorWithTheAPIMessage(t *testing.T) {
	srv := newOAuthServer(t, "")
	srv.tokenFail = true
	o := NewOAuth("client-1", "refresh-secret-0")

	_, err := NewInvoice(WithBaseURL(srv.URL), WithOAuth(o)).Companies()

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *APIError", err)
	}
	if apiErr.Detail != "refresh token revoked" || apiErr.Code != "invalid_grant" {
		t.Errorf("err = %+v", apiErr)
	}
	if strings.Contains(err.Error(), "refresh-secret-0") {
		t.Errorf("error leaks the refresh token: %v", err)
	}
}

func TestFixedAPIKeyIsUnchangedAndNeverRetried(t *testing.T) {
	srv := newOAuthServer(t, "other")

	_, err := NewInvoice(WithBaseURL(srv.URL), WithAPIKey("fixed-key")).Companies()

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("err = %v, want *APIError 401", err)
	}
	if len(srv.apiAuth) != 1 || srv.apiAuth[0] != "Bearer fixed-key" {
		t.Errorf("API calls = %v, want one with the fixed key", srv.apiAuth)
	}
	if srv.tokenCalls.Load() != 0 {
		t.Error("a fixed key must never call /oauth/token")
	}
}

func TestOAuthTokensNeverAppearInPrintedValues(t *testing.T) {
	o := NewOAuth("client-1", "refresh-secret",
		WithOAuthAccessToken("access-secret"),
		WithOAuthExpiresAt(time.Now().Add(time.Hour)),
	)
	pair := TokenPair{AccessToken: "access-secret", RefreshToken: "refresh-secret"}

	for _, printed := range []string{
		fmt.Sprint(o), fmt.Sprintf("%v", o), fmt.Sprintf("%+v", o), fmt.Sprintf("%#v", o),
		fmt.Sprint(pair), fmt.Sprintf("%+v", pair), fmt.Sprintf("%#v", pair),
	} {
		if strings.Contains(printed, "secret") {
			t.Errorf("printed value leaks a token: %s", printed)
		}
	}
}

func TestOAuthAuthBaseURLOverridesTheClientHost(t *testing.T) {
	auth := newOAuthServer(t, "")
	api := newOAuthServer(t, "access-1")
	o := NewOAuth("client-1", "refresh-0", WithOAuthBaseURL(auth.URL+"/"))

	if _, err := NewInvoice(WithBaseURL(api.URL), WithOAuth(o)).Companies(); err != nil {
		t.Fatalf("Companies: %v", err)
	}

	if auth.tokenCalls.Load() != 1 || api.tokenCalls.Load() != 0 {
		t.Errorf("token calls auth=%d api=%d, want 1 and 0", auth.tokenCalls.Load(), api.tokenCalls.Load())
	}
}
