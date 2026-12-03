package stackin

import (
	"errors"
	"net/http"
	"testing"
)

func TestXMLReturnsTheDocumentAsText(t *testing.T) {
	body := `<?xml version="1.0" encoding="UTF-8"?><nfeProc><NFe/></nfeProc>`
	url, got := routeServer(t, http.StatusOK, body)

	xml, err := NewInvoice(WithBaseURL(url), WithAPIKey("k")).XML("35240112345678000190550010000000011000000011", NFE)
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.path != "/api/v1/invoices/35240112345678000190550010000000011000000011/xml" {
		t.Errorf("request = %s %s", got.method, got.path)
	}
	if got.query["document_type"][0] != "nfe" {
		t.Errorf("query = %v", got.query)
	}
	if xml != body {
		t.Errorf("xml = %q, want %q", xml, body)
	}
}

func TestXMLSendsTheDocumentTypeOfAnNFSe(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `<NFSe/>`)

	if _, err := NewInvoice(WithBaseURL(url), WithAPIKey("k")).XML("abc", NFSE); err != nil {
		t.Fatal(err)
	}
	if got.query["document_type"][0] != "nfse" {
		t.Errorf("query = %v", got.query)
	}
}

func TestXMLEscapesTheAccessKey(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `<x/>`)
	inv := NewInvoice(WithBaseURL(url), WithAPIKey("k"))

	if _, err := inv.XML("a/b", NFE); err != nil {
		t.Fatal(err)
	}
	if got.path != "/api/v1/invoices/a%2Fb/xml" {
		t.Errorf("path = %q", got.path)
	}
	_, err := inv.XML("..", NFE)
	wantRefusal(t, err, "path segment")
	if got.calls != 1 {
		t.Errorf("calls = %d, want 1", got.calls)
	}
}

func TestXMLMapsTheAPIErrors(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		url, _ := routeServer(t, status, `{"detail":"refused"}`)

		_, err := NewInvoice(WithBaseURL(url), WithAPIKey("k")).XML("abc", NFE)
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
			t.Errorf("status %d: err = %v, want *APIError", status, err)
		}
	}
}
