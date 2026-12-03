package stackin

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// OrderStatuses are the statuses an integration's order can be filtered by.
var OrderStatuses = []string{
	"received",
	"pending_payment",
	"awaiting_manual",
	"pending_fiscal_map",
	"pending_tax_id",
	"pending_address",
	"issuing",
	"authorized",
	"rejected",
	"failed",
	"cancelled",
}

// Integrations reads the platform accounts connected to the company
// (/integrations), read only: connecting and reporting orders belong to the
// connector. It reads the credential's own environment and needs
// integration:read on an OAuth credential.
//
// It is company data: WithCompany and ForCompany pick the company.
type Integrations struct {
	transport
}

func NewIntegrations(opts ...Option) *Integrations {
	return &Integrations{transport: newTransport(opts...)}
}

// ForCompany returns a copy of the client bound to another company, for
// the calls chained on it. The receiver is left as it was.
func (i *Integrations) ForCompany(company string) *Integrations {
	bound := *i
	bound.Company = company
	return &bound
}

// OrderQuery narrows an integration's orders. Every field is optional; the
// zero value asks for the first page with the API's own defaults.
type OrderQuery struct {
	// Status is one of OrderStatuses.
	Status string
	// Page starts at 1, PerPage is 1 to 100.
	Page    int
	PerPage int
}

// List returns every integration of the company, uninstalled ones included,
// with its order counts. A plain list, not a page.
func (i *Integrations) List() ([]map[string]any, error) {
	raw, err := i.send(http.MethodGet, "/integrations", nil, nil)
	if err != nil {
		return nil, err
	}
	return decodeRows(raw)
}

// Get returns one integration by the id List returns. An id this company
// does not have is an *APIError 404.
func (i *Integrations) Get(integrationID string) (map[string]any, error) {
	id, err := segment(integrationID)
	if err != nil {
		return nil, err
	}
	return i.request(http.MethodGet, "/integrations/"+id, nil, nil)
}

// Orders returns a page of the integration's orders, most recently updated
// first.
func (i *Integrations) Orders(integrationID string, query OrderQuery) (map[string]any, error) {
	id, err := segment(integrationID)
	if err != nil {
		return nil, err
	}
	if query.Status != "" && !knownOrderStatus(query.Status) {
		return nil, &InvoiceError{Message: fmt.Sprintf(
			"unknown status: %s. Known: %s", query.Status, strings.Join(OrderStatuses, ", "),
		)}
	}
	if query.Page != 0 && (query.Page < 1 || query.Page > 10000) {
		return nil, &InvoiceError{Message: "page must be 1 to 10000"}
	}
	if query.PerPage != 0 && (query.PerPage < 1 || query.PerPage > 100) {
		return nil, &InvoiceError{Message: "per_page must be 1 to 100"}
	}
	params := url.Values{}
	if query.Status != "" {
		params.Set("status", query.Status)
	}
	if query.Page > 0 {
		params.Set("page", strconv.Itoa(query.Page))
	}
	if query.PerPage > 0 {
		params.Set("per_page", strconv.Itoa(query.PerPage))
	}
	return i.request(http.MethodGet, "/integrations/"+id+"/orders", nil, params)
}

// DataRequests returns the personal-data requests the platform forwarded,
// newest first. A plain list, not a page.
func (i *Integrations) DataRequests(integrationID string) ([]map[string]any, error) {
	id, err := segment(integrationID)
	if err != nil {
		return nil, err
	}
	raw, err := i.send(http.MethodGet, "/integrations/"+id+"/data-requests", nil, nil)
	if err != nil {
		return nil, err
	}
	return decodeRows(raw)
}

func knownOrderStatus(status string) bool {
	for _, known := range OrderStatuses {
		if status == known {
			return true
		}
	}
	return false
}
