package stackin

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestNFSeProfileWithoutQuerySendsNoParams(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"service_code":"010700"}`)

	profile, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).NFSeProfile(NFSeProfileQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/company/nfse-profile" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if profile["service_code"] != "010700" {
		t.Errorf("profile = %v", profile)
	}
}

func TestNFSeProfileSendsTheQuery(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)

	_, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).ForCompany("acme").NFSeProfile(NFSeProfileQuery{
		ServiceCode:    "1.07",
		CompetenceDate: time.Date(2026, 3, 9, 22, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.query["service_code"][0] != "1.07" || got.query["competence_date"][0] != "2026-03-09" {
		t.Errorf("query = %v", got.query)
	}
	if got.company != "acme" {
		t.Errorf("company = %q", got.company)
	}
}

func TestDocumentCountersIsAPlainList(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"document_type":"nfe","series":"1","next_number":12}]`)

	rows, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).DocumentCounters()
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/company/document-counters" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if len(rows) != 1 || rows[0]["next_number"] != float64(12) {
		t.Errorf("rows = %v", rows)
	}
}

func TestConnectedAppsIsAPlainList(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"name":"Shop","scopes":["invoice:read"]}]`)

	rows, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).ConnectedApps()
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/company/connected-apps" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if len(rows) != 1 || rows[0]["name"] != "Shop" {
		t.Errorf("rows = %v", rows)
	}
}

func TestCompanyReadsMapTheAPIErrors(t *testing.T) {
	calls := map[string]func(*Company) error{
		"nfse-profile":     func(c *Company) error { _, err := c.NFSeProfile(NFSeProfileQuery{}); return err },
		"document-counter": func(c *Company) error { _, err := c.DocumentCounters(); return err },
		"set-counter": func(c *Company) error {
			_, err := c.SetDocumentCounter(DocumentCounterUpdate{DocumentType: NFE, NextNumber: 5})
			return err
		},
		"connected-apps": func(c *Company) error { _, err := c.ConnectedApps(); return err },
	}
	for name, call := range calls {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
			url, _ := routeServer(t, status, `{"detail":"refused"}`)

			err := call(NewCompany(WithBaseURL(url), WithAPIKey("k")))
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
				t.Errorf("%s %d: err = %v, want *APIError", name, status, err)
			}
		}
	}
}
