package stackin

import (
	"errors"
	"net/http"
	"testing"
)

func TestIntegrationsListIsAPlainList(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"id":"i-1","provider":"shop"}]`)

	rows, err := NewIntegrations(WithBaseURL(url), WithAPIKey("k")).ForCompany("acme").List()
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/integrations" || got.company != "acme" {
		t.Errorf("request = %s %s, company %q", got.method, got.uri, got.company)
	}
	if len(rows) != 1 || rows[0]["id"] != "i-1" {
		t.Errorf("rows = %v", rows)
	}
}

func TestIntegrationsGetReadsOne(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"id":"i-1","provider":"shop"}`)

	integration, err := NewIntegrations(WithBaseURL(url), WithAPIKey("k")).Get("i-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/integrations/i-1" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if integration["provider"] != "shop" {
		t.Errorf("integration = %v", integration)
	}
}

func TestIntegrationsOrdersWithoutQuerySendsNoParams(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"items":[{"id":"o-1"}],"total":1}`)

	page, err := NewIntegrations(WithBaseURL(url), WithAPIKey("k")).Orders("i-1", OrderQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/integrations/i-1/orders" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if page["total"] != float64(1) {
		t.Errorf("page = %v", page)
	}
}

func TestIntegrationsOrdersSendsTheQuery(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)

	_, err := NewIntegrations(WithBaseURL(url), WithAPIKey("k")).Orders("i-1", OrderQuery{Status: "authorized", Page: 2, PerPage: 50})
	if err != nil {
		t.Fatal(err)
	}
	if got.query["status"][0] != "authorized" || got.query["page"][0] != "2" || got.query["per_page"][0] != "50" {
		t.Errorf("query = %v", got.query)
	}
}

func TestIntegrationsDataRequestsIsAPlainList(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"id":"d-1"}]`)

	rows, err := NewIntegrations(WithBaseURL(url), WithAPIKey("k")).DataRequests("i-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/integrations/i-1/data-requests" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if len(rows) != 1 || rows[0]["id"] != "d-1" {
		t.Errorf("rows = %v", rows)
	}
}

func TestIntegrationsEscapeTheID(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)
	integrations := NewIntegrations(WithBaseURL(url), WithAPIKey("k"))

	if _, err := integrations.Get("a/b"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/api/v1/integrations/a%2Fb" {
		t.Errorf("path = %q", got.path)
	}
	_, err := integrations.Get("..")
	wantRefusal(t, err, "path segment")
	_, err = integrations.Orders("", OrderQuery{})
	wantRefusal(t, err, "path segment")
	_, err = integrations.DataRequests("..")
	wantRefusal(t, err, "path segment")
	if got.calls != 1 {
		t.Errorf("calls = %d, want 1", got.calls)
	}
}

func TestIntegrationsMapTheAPIErrors(t *testing.T) {
	calls := map[string]func(*Integrations) error{
		"list":          func(i *Integrations) error { _, err := i.List(); return err },
		"get":           func(i *Integrations) error { _, err := i.Get("i-1"); return err },
		"orders":        func(i *Integrations) error { _, err := i.Orders("i-1", OrderQuery{}); return err },
		"data-requests": func(i *Integrations) error { _, err := i.DataRequests("i-1"); return err },
	}
	for name, call := range calls {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
			url, _ := routeServer(t, status, `{"detail":{"code":"integration_not_found"}}`)

			err := call(NewIntegrations(WithBaseURL(url), WithAPIKey("k")))
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
				t.Errorf("%s %d: err = %v, want *APIError", name, status, err)
			}
		}
	}
}

func TestIntegrationsOrdersRefuseWhatTheAPIWouldWithoutARequest(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)
	integrations := NewIntegrations(WithBaseURL(url), WithAPIKey("k"))

	cases := []struct {
		query    OrderQuery
		fragment string
	}{
		{OrderQuery{Status: "paid"}, "unknown status"},
		{OrderQuery{Page: -1}, "page"},
		{OrderQuery{Page: 10001}, "page"},
		{OrderQuery{PerPage: -1}, "per_page"},
		{OrderQuery{PerPage: 101}, "per_page"},
	}
	for _, c := range cases {
		_, err := integrations.Orders("i-1", c.query)
		wantRefusal(t, err, c.fragment)
	}
	if got.calls != 0 {
		t.Errorf("calls = %d, want 0", got.calls)
	}
}
