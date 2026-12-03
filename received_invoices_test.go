package stackin

import (
	"errors"
	"net/http"
	"testing"
)

func TestReceivedStatsWithoutDaysSendsNoParams(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"total":4,"pending":1}`)

	stats, err := NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k")).Stats(0)
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/received-invoices/stats" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if stats["total"] != float64(4) {
		t.Errorf("stats = %v", stats)
	}
}

func TestReceivedStatsSendsDaysAndCompany(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)

	if _, err := NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k")).ForCompany("acme").Stats(90); err != nil {
		t.Fatal(err)
	}
	if got.query["days"][0] != "90" || got.company != "acme" {
		t.Errorf("query = %v, company = %q", got.query, got.company)
	}
}

func TestReceivedStatsRefusesDaysOutOfRange(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)
	received := NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k"))

	for _, days := range []int{-1, 366} {
		_, err := received.Stats(days)
		wantRefusal(t, err, "days")
	}
	if got.calls != 0 {
		t.Errorf("calls = %d, want 0", got.calls)
	}
}

func TestReceivedDetailReadsOneDocument(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"id":"r-1","events":[]}`)

	detail, err := NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k")).Detail("r-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/received-invoices/r-1/detail" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if detail["id"] != "r-1" {
		t.Errorf("detail = %v", detail)
	}
}

func TestReceivedDetailAndPdfEscapeTheID(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)
	received := NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k"))

	if _, err := received.Detail("a/b"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/api/v1/received-invoices/a%2Fb/detail" {
		t.Errorf("path = %q", got.path)
	}
	if _, err := received.Pdf("a/b"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/api/v1/received-invoices/a%2Fb/pdf" {
		t.Errorf("path = %q", got.path)
	}
	_, err := received.Detail("..")
	wantRefusal(t, err, "path segment")
	_, err = received.Pdf("")
	wantRefusal(t, err, "path segment")
	if got.calls != 2 {
		t.Errorf("calls = %d, want 2", got.calls)
	}
}

func TestReceivedPdfReturnsTheBytesUntouched(t *testing.T) {
	body := "%PDF-1.4 \x00\xff danfe"
	url, got := routeServer(t, http.StatusOK, body)

	pdf, err := NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k")).Pdf("r-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/received-invoices/r-1/pdf" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if string(pdf) != body {
		t.Errorf("pdf = %q, want %q", pdf, body)
	}
}

func TestReceivedInvoicesMapTheAPIErrors(t *testing.T) {
	calls := map[string]func(*ReceivedInvoices) error{
		"stats":  func(r *ReceivedInvoices) error { _, err := r.Stats(7); return err },
		"detail": func(r *ReceivedInvoices) error { _, err := r.Detail("r-1"); return err },
		"pdf":    func(r *ReceivedInvoices) error { _, err := r.Pdf("r-1"); return err },
	}
	for name, call := range calls {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
			url, _ := routeServer(t, status, `{"detail":"refused"}`)

			err := call(NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k")))
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
				t.Errorf("%s %d: err = %v, want *APIError", name, status, err)
			}
		}
	}
}

func TestReceivedPdfPaymentRequiredIsTyped(t *testing.T) {
	url, _ := routeServer(t, http.StatusPaymentRequired, `{"detail":{"code":"RECEIVED_PAYMENT_REQUIRED","message":"no credit"}}`)

	_, err := NewReceivedInvoices(WithBaseURL(url), WithAPIKey("k")).Pdf("r-1")
	var payment *PaymentRequiredError
	if !errors.As(err, &payment) || payment.Code != "RECEIVED_PAYMENT_REQUIRED" {
		t.Fatalf("err = %v, want *PaymentRequiredError", err)
	}
}
