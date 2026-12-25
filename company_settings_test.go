package stackin

import (
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func TestSetDocumentCounterPutsTheCounter(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"document_type":"nfe","series":"2","next_number":1501}`)

	row, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).ForCompany("acme").SetDocumentCounter(DocumentCounterUpdate{
		DocumentType: NFE,
		Series:       "2",
		NextNumber:   1501,
	})
	if err != nil {
		t.Fatal(err)
	}

	if got.method != http.MethodPut || got.uri != "/api/v1/company/document-counters" || got.company != "acme" {
		t.Errorf("request = %s %s for %q", got.method, got.uri, got.company)
	}

	want := map[string]any{"document_type": "nfe", "series": "2", "next_number": float64(1501)}
	if !reflect.DeepEqual(got.body, want) {
		t.Errorf("body = %v, want %v", got.body, want)
	}

	if !reflect.DeepEqual(row, want) {
		t.Errorf("row = %v, want %v", row, want)
	}
}

func TestSetDocumentCounterDefaultsTheSeries(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{}`)

	_, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).SetDocumentCounter(DocumentCounterUpdate{
		DocumentType: NFSE,
		NextNumber:   maxDocumentNumber,
	})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]any{"document_type": "nfse", "series": "1", "next_number": float64(maxDocumentNumber)}
	if !reflect.DeepEqual(got.body, want) {
		t.Errorf("body = %v, want %v", got.body, want)
	}
}

func TestSetDocumentCounterRefusesBeforeTheCall(t *testing.T) {
	cases := map[string]DocumentCounterUpdate{
		"type":     {DocumentType: "nfce", NextNumber: 5},
		"no type":  {NextNumber: 5},
		"series":   {DocumentType: NFE, Series: "1234", NextNumber: 5},
		"zero":     {DocumentType: NFE},
		"negative": {DocumentType: NFE, NextNumber: -1},
		"too high": {DocumentType: NFE, NextNumber: maxDocumentNumber + 1},
	}

	for name, counter := range cases {
		url, got := routeServer(t, http.StatusOK, `{}`)

		_, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).SetDocumentCounter(counter)

		var invoiceErr *InvoiceError
		if !errors.As(err, &invoiceErr) {
			t.Errorf("%s: err = %v, want *InvoiceError", name, err)
		}

		if got.method != "" {
			t.Errorf("%s: the request was sent", name)
		}
	}
}

func TestCompanyUpdateSendsReceivedSyncEnabledTrueAndFalse(t *testing.T) {
	for _, value := range []bool{true, false} {
		url, got := routeServer(t, http.StatusOK, `{"ready":true}`)
		v := value

		if _, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).Update(CompanyUpdate{ReceivedSyncEnabled: &v}); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got.body, map[string]any{"received_sync_enabled": value}) {
			t.Errorf("body = %v, want received_sync_enabled %v", got.body, value)
		}
	}
}

func TestCompanyUpdateSendsNFSeRecipientCPFAddress(t *testing.T) {
	for _, value := range []string{"1", "0", ""} {
		url, got := routeServer(t, http.StatusOK, `{"ready":true}`)
		v := value

		_, err := NewCompany(WithBaseURL(url), WithAPIKey("k")).Update(CompanyUpdate{
			FiscalFields: &FiscalFields{NFSeRecipientCPFAddress: &v},
		})
		if err != nil {
			t.Fatal(err)
		}

		want := map[string]any{"fiscal_fields": map[string]any{"nfse_recipient_cpf_address": value}}
		if !reflect.DeepEqual(got.body, want) {
			t.Errorf("body = %v, want %v", got.body, want)
		}
	}
}

func TestCompanyUpdateRefusesAnotherNFSeRecipientCPFAddress(t *testing.T) {
	value := "2"

	_, err := NewCompany(WithBaseURL("https://sdk.test"), WithAPIKey("k")).Update(CompanyUpdate{
		FiscalFields: &FiscalFields{NFSeRecipientCPFAddress: &value},
	})

	var invoiceErr *InvoiceError
	if !errors.As(err, &invoiceErr) {
		t.Errorf("err = %v, want *InvoiceError", err)
	}
}
