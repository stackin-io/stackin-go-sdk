package stackin

import (
	"errors"
	"net/http"
	"testing"
)

func TestCountriesIsAPlainList(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"code":"BR","name":"Brasil"}]`)

	rows, err := NewFiscalReference(WithBaseURL(url), WithAPIKey("k")).Countries()
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/countries" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if len(rows) != 1 || rows[0]["code"] != "BR" {
		t.Errorf("rows = %v", rows)
	}
}

func TestSubdivisionsAndFiscalFieldsReadByCountry(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"code":"SP"}]`)
	reference := NewFiscalReference(WithBaseURL(url), WithAPIKey("k"))

	rows, err := reference.Subdivisions("BR")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/countries/BR/subdivisions" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if len(rows) != 1 || rows[0]["code"] != "SP" {
		t.Errorf("rows = %v", rows)
	}

	if _, err := reference.FiscalFields("BR"); err != nil {
		t.Fatal(err)
	}
	if got.uri != "/api/v1/countries/BR/fiscal-fields" {
		t.Errorf("uri = %s", got.uri)
	}
}

func TestCountryRoutesEscapeTheCode(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[]`)
	reference := NewFiscalReference(WithBaseURL(url), WithAPIKey("k"))

	if _, err := reference.Subdivisions("a/b"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/api/v1/countries/a%2Fb/subdivisions" {
		t.Errorf("path = %q", got.path)
	}
	_, err := reference.FiscalFields("..")
	wantRefusal(t, err, "path segment")
	if got.calls != 1 {
		t.Errorf("calls = %d, want 1", got.calls)
	}
}

func TestItemFieldsReadByDocumentType(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `[{"name":"ncm"}]`)
	reference := NewFiscalReference(WithBaseURL(url), WithAPIKey("k"))

	rows, err := reference.ItemFields(NFE)
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/document-types/nfe/item-fields" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if len(rows) != 1 || rows[0]["name"] != "ncm" {
		t.Errorf("rows = %v", rows)
	}

	_, err = reference.ItemFields("")
	wantRefusal(t, err, "path segment")
}

func TestPostalCodeReadsOneAddress(t *testing.T) {
	url, got := routeServer(t, http.StatusOK, `{"zip_code":"01310100","state":"SP","city_code":"3550308"}`)
	reference := NewFiscalReference(WithBaseURL(url), WithAPIKey("k"))

	address, err := reference.PostalCode("01310100")
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.uri != "/api/v1/postal-codes/01310100" {
		t.Errorf("request = %s %s", got.method, got.uri)
	}
	if address["city_code"] != "3550308" {
		t.Errorf("address = %v", address)
	}

	if _, err := reference.PostalCode("01310-100"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/api/v1/postal-codes/01310-100" {
		t.Errorf("path = %q", got.path)
	}
}

func TestReferenceMetaMapsTheAPIErrors(t *testing.T) {
	calls := map[string]func(*FiscalReference) error{
		"countries":    func(r *FiscalReference) error { _, err := r.Countries(); return err },
		"subdivisions": func(r *FiscalReference) error { _, err := r.Subdivisions("BR"); return err },
		"fiscal":       func(r *FiscalReference) error { _, err := r.FiscalFields("BR"); return err },
		"item-fields":  func(r *FiscalReference) error { _, err := r.ItemFields(NFSE); return err },
		"postal-code":  func(r *FiscalReference) error { _, err := r.PostalCode("01310100"); return err },
	}
	for name, call := range calls {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
			url, _ := routeServer(t, status, `{"detail":"refused"}`)

			err := call(NewFiscalReference(WithBaseURL(url), WithAPIKey("k")))
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != status {
				t.Errorf("%s %d: err = %v, want *APIError", name, status, err)
			}
		}
	}
}
