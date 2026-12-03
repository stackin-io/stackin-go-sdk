package stackin

import (
	"net/http"
	"net/url"
	"strconv"
)

// ReceivedInvoices reads the documents other companies issued against the
// company: the counts, one document in full and its DANFE. Listing them,
// the XML, the manifestation and the sync stay on Invoice.
//
// It is company data: WithCompany and ForCompany pick the company, and it
// reads the credential's own environment.
type ReceivedInvoices struct {
	transport
}

func NewReceivedInvoices(opts ...Option) *ReceivedInvoices {
	return &ReceivedInvoices{transport: newTransport(opts...)}
}

// ForCompany returns a copy of the client bound to another company, for
// the calls chained on it. The receiver is left as it was.
func (r *ReceivedInvoices) ForCompany(company string) *ReceivedInvoices {
	bound := *r
	bound.Company = company
	return &bound
}

// Stats counts what suppliers issued against the company over the last
// days (1 to 365): documents, amount, suppliers and the answers still
// pending. Zero days sends nothing and the API answers for 30.
func (r *ReceivedInvoices) Stats(days int) (map[string]any, error) {
	params := url.Values{}
	if days != 0 {
		if days < 1 || days > 365 {
			return nil, &InvoiceError{Message: "days must be 1 to 365"}
		}
		params.Set("days", strconv.Itoa(days))
	}
	return r.request(http.MethodGet, "/received-invoices/stats", nil, params)
}

// Detail reads one received document by the id the listing returns: its
// summary, the full NF-e once it arrived, and its events. An id this
// company does not have is an *APIError 404.
func (r *ReceivedInvoices) Detail(receivedID string) (map[string]any, error) {
	id, err := segment(receivedID)
	if err != nil {
		return nil, err
	}
	return r.request(http.MethodGet, "/received-invoices/"+id+"/detail", nil, nil)
}

// Pdf returns the DANFE of a received document as raw bytes, drawn from the
// stored procNFe. It is an *APIError 404 until the full document arrived,
// and a *PaymentRequiredError on 402.
func (r *ReceivedInvoices) Pdf(receivedID string) ([]byte, error) {
	id, err := segment(receivedID)
	if err != nil {
		return nil, err
	}
	return r.send(http.MethodGet, "/received-invoices/"+id+"/pdf", nil, nil)
}
