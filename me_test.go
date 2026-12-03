package stackin

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestMeReadsEachRoute(t *testing.T) {
	cases := []struct {
		name string
		path string
		call func(*Me) error
	}{
		{"profile", "/api/v1/me", func(m *Me) error { _, err := m.Profile(); return err }},
		{"account", "/api/v1/me/account", func(m *Me) error { _, err := m.Account(); return err }},
		{"usage", "/api/v1/me/account/usage", func(m *Me) error { _, err := m.Usage(); return err }},
		{"usage details", "/api/v1/me/account/usage/details", func(m *Me) error { _, err := m.UsageDetails(); return err }},
		{"notifications", "/api/v1/me/notifications", func(m *Me) error { _, err := m.Notifications(NotificationQuery{}); return err }},
		{"credit transactions", "/api/v1/me/account/credit-transactions", func(m *Me) error {
			_, err := m.CreditTransactions(CreditQuery{})
			return err
		}},
	}
	for _, c := range cases {
		url, got := routeServer(t, http.StatusOK, `{"id":"u-1"}`)

		if err := c.call(NewMe(WithBaseURL(url), WithAPIKey("k"))); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got.method != http.MethodGet || got.uri != c.path {
			t.Errorf("%s: request = %s %s, want GET %s", c.name, got.method, got.uri, c.path)
		}
	}
}

func TestMeProfileParsesTheAnswer(t *testing.T) {
	url, _ := routeServer(t, http.StatusOK, `{"id":"u-1","email":"ana@example.com","locale":"pt-BR"}`)

	profile, err := NewMe(WithBaseURL(url), WithAPIKey("k")).Profile()
	if err != nil {
		t.Fatal(err)
	}
	if profile["email"] != "ana@example.com" || profile["locale"] != "pt-BR" {
		t.Errorf("profile = %v", profile)
	}
}

func TestMePlansAndCreditPacksArePlainLists(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"slug":"pro"}]`)
	me := NewMe(WithBaseURL(url), WithAPIKey("k"))

	plans, err := me.Plans()
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/me/account/plans" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if len(plans) != 1 || plans[0]["slug"] != "pro" {
		t.Errorf("plans = %v", plans)
	}

	packs, err := me.CreditPacks()
	if err != nil {
		t.Fatal(err)
	}
	if got.uri != "/api/v1/me/account/credit-packs" || len(packs) != 1 {
		t.Errorf("uri = %s, packs = %v", got.uri, packs)
	}
}

func TestMeCreditTransactionsSendsTheQuery(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"items":[],"total":0}`)

	_, err := NewMe(WithBaseURL(url), WithAPIKey("k")).CreditTransactions(CreditQuery{
		PageQuery: PageQuery{Limit: 10, Offset: 20, OrderBy: "asc"},
		Type:      "purchase",
		CompanyID: "c-1",
		Since:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"limit": "10", "offset": "20", "order_by": "asc",
		"type": "purchase", "company_id": "c-1", "since": "2026-01-02T03:04:05Z",
	}
	for key, value := range want {
		if len(got.query[key]) != 1 || got.query[key][0] != value {
			t.Errorf("query[%s] = %v, want %s", key, got.query[key], value)
		}
	}
}

func TestMeNotificationsSendsLimitAndOffset(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"items":[{"id":"n-1"}],"unread":1,"total":1}`)

	inbox, err := NewMe(WithBaseURL(url), WithAPIKey("k")).Notifications(NotificationQuery{Limit: 5, Offset: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got.query["limit"][0] != "5" || got.query["offset"][0] != "10" {
		t.Errorf("query = %v", got.query)
	}
	if inbox["unread"] != float64(1) {
		t.Errorf("inbox = %v", inbox)
	}
}

func TestMeMarkNotificationReadPostsAndEscapes(t *testing.T) {
	url, got := routeServer(t, http.StatusNoContent, ``)
	me := NewMe(WithBaseURL(url), WithAPIKey("k"))

	if err := me.MarkNotificationRead("n/1"); err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodPost || got.path != "/api/v1/me/notifications/n%2F1/read" {
		t.Errorf("request = %s %s", got.method, got.path)
	}
	wantRefusal(t, me.MarkNotificationRead(".."), "path segment")
	if got.calls != 1 {
		t.Errorf("calls = %d, want 1", got.calls)
	}
}

func TestMeMarkAllNotificationsReadPosts(t *testing.T) {
	url, got := routeServer(t, http.StatusNoContent, ``)

	if err := NewMe(WithBaseURL(url), WithAPIKey("k")).MarkAllNotificationsRead(); err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodPost || got.uri != "/api/v1/me/notifications/read-all" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
}

func TestMeNotificationOfAnotherUserIs404(t *testing.T) {
	url, _ := routeServer(t, http.StatusNotFound, `{"detail":"Notification not found."}`)

	err := NewMe(WithBaseURL(url), WithAPIKey("k")).MarkNotificationRead("n-9")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("err = %v, want *APIError 404", err)
	}
}

func TestMeAnAPIKeyGetsUserRequired(t *testing.T) {
	reply := `{"detail":{"error":"user_required","error_description":"This route reads a person's own data."}}`
	calls := map[string]func(*Me) error{
		"profile":       func(m *Me) error { _, err := m.Profile(); return err },
		"account":       func(m *Me) error { _, err := m.Account(); return err },
		"usage":         func(m *Me) error { _, err := m.Usage(); return err },
		"usage details": func(m *Me) error { _, err := m.UsageDetails(); return err },
		"plans":         func(m *Me) error { _, err := m.Plans(); return err },
		"credit tx":     func(m *Me) error { _, err := m.CreditTransactions(CreditQuery{}); return err },
		"credit packs":  func(m *Me) error { _, err := m.CreditPacks(); return err },
		"notifications": func(m *Me) error { _, err := m.Notifications(NotificationQuery{}); return err },
		"mark one":      func(m *Me) error { return m.MarkNotificationRead("n-1") },
		"mark all":      func(m *Me) error { return m.MarkAllNotificationsRead() },
	}
	for name, call := range calls {
		url, _ := routeServer(t, http.StatusForbidden, reply)

		err := call(NewMe(WithBaseURL(url), WithAPIKey("k")))
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden {
			t.Errorf("%s: err = %v, want *APIError 403", name, err)
			continue
		}
		if !strings.Contains(apiErr.Detail, "user_required") {
			t.Errorf("%s: detail = %q, want it to carry user_required", name, apiErr.Detail)
		}
	}
}

func TestMeMapsTheOtherAPIErrors(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		url, _ := routeServer(t, status, `{"detail":"refused"}`)

		_, err := NewMe(WithBaseURL(url), WithAPIKey("k")).Profile()
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
			t.Errorf("status %d: err = %v, want *APIError", status, err)
		}
	}
}

func TestMeListingsRefuseWhatTheAPIWouldWithoutARequest(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)
	me := NewMe(WithBaseURL(url), WithAPIKey("k"))

	for _, c := range []struct{ limit, offset int }{{-1, 0}, {101, 0}, {10, -1}} {
		_, err := me.Notifications(NotificationQuery{Limit: c.limit, Offset: c.offset})
		wantRefusal(t, err, "must be")
		_, err = me.CreditTransactions(CreditQuery{PageQuery: PageQuery{Limit: c.limit, Offset: c.offset}})
		wantRefusal(t, err, "must be")
	}
	if got.calls != 0 {
		t.Errorf("calls = %d, want 0", got.calls)
	}
}
