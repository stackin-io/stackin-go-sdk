package stackin

import (
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Me reads the person behind an OAuth token: their profile, the account
// they bill on and their notifications. An API key belongs to a company,
// not a person, so every call here answers an *APIError 403 whose Detail
// carries user_required; an OAuth token without the scope gets
// insufficient_scope. The scopes are account:read (Profile, Account),
// billing:read (Usage, UsageDetails, Plans, CreditTransactions,
// CreditPacks) and notifications.
//
// Only the companies the token was granted are counted and listed. No
// company needs naming, but ForCompany still sends one when a token covers
// several.
type Me struct {
	transport
}

func NewMe(opts ...Option) *Me {
	return &Me{transport: newTransport(opts...)}
}

// ForCompany returns a copy of the client bound to another company, for
// the calls chained on it. The receiver is left as it was.
func (m *Me) ForCompany(company string) *Me {
	bound := *m
	bound.Company = company
	return &bound
}

// CreditQuery narrows the account's credit ledger. Every field is
// optional.
type CreditQuery struct {
	PageQuery
	// Type filters by kind of transaction, at most 20 characters.
	Type string
	// CompanyID narrows the ledger to one covered company.
	CompanyID string
	// Since keeps the transactions from this moment on, sent as RFC 3339.
	Since time.Time
}

// NotificationQuery pages the notification inbox. Limit is 1 to 100.
type NotificationQuery struct {
	Limit  int
	Offset int
}

// Profile reads the user who approved the token: id, e-mail, name and
// language (GET /me).
func (m *Me) Profile() (map[string]any, error) {
	return m.request(http.MethodGet, "/me", nil, nil)
}

// Account reads the account the user bills on, its balance and the
// companies it pays for that the token covers (GET /me/account).
func (m *Me) Account() (map[string]any, error) {
	return m.request(http.MethodGet, "/me/account", nil, nil)
}

// Usage reads the plan and how much of it the account has used, account
// wide (GET /me/account/usage). Invoice.Usage is the company's own view.
func (m *Me) Usage() (map[string]any, error) {
	return m.request(http.MethodGet, "/me/account/usage", nil, nil)
}

// UsageDetails reads the usage by company and day, the money charged and
// the next renewal (GET /me/account/usage/details).
func (m *Me) UsageDetails() (map[string]any, error) {
	return m.request(http.MethodGet, "/me/account/usage/details", nil, nil)
}

// Plans lists the plans the account can switch to without checkout. A plain
// list.
func (m *Me) Plans() ([]map[string]any, error) {
	raw, err := m.send(http.MethodGet, "/me/account/plans", nil, nil)
	if err != nil {
		return nil, err
	}
	return decodeRows(raw)
}

// CreditTransactions returns a page of the account's ledger: purchases,
// grants and consumption. It is empty unless the user owns the account.
func (m *Me) CreditTransactions(query CreditQuery) (map[string]any, error) {
	if err := checkWindow(query.Limit, query.Offset); err != nil {
		return nil, err
	}
	params := query.PageQuery.values()
	if query.Type != "" {
		params.Set("type", query.Type)
	}
	if query.CompanyID != "" {
		params.Set("company_id", query.CompanyID)
	}
	if !query.Since.IsZero() {
		params.Set("since", query.Since.Format(time.RFC3339))
	}
	return m.request(http.MethodGet, "/me/account/credit-transactions", nil, params)
}

// CreditPacks lists the credit packs available for purchase. A plain list.
func (m *Me) CreditPacks() ([]map[string]any, error) {
	raw, err := m.send(http.MethodGet, "/me/account/credit-packs", nil, nil)
	if err != nil {
		return nil, err
	}
	return decodeRows(raw)
}

// Notifications returns a page of the user's notifications about the
// companies the token covers, or about none, unread first, with the unread
// count and the total.
func (m *Me) Notifications(query NotificationQuery) (map[string]any, error) {
	if err := checkWindow(query.Limit, query.Offset); err != nil {
		return nil, err
	}
	params := url.Values{}
	if query.Limit > 0 {
		params.Set("limit", strconv.Itoa(query.Limit))
	}
	if query.Offset > 0 {
		params.Set("offset", strconv.Itoa(query.Offset))
	}
	return m.request(http.MethodGet, "/me/notifications", nil, params)
}

// MarkNotificationRead marks one notification read. An id the inbox does
// not show is an *APIError 404.
func (m *Me) MarkNotificationRead(notificationID string) error {
	id, err := segment(notificationID)
	if err != nil {
		return err
	}
	_, err = m.send(http.MethodPost, "/me/notifications/"+id+"/read", nil, nil)
	return err
}

// MarkAllNotificationsRead marks every open notification the inbox shows
// as read.
func (m *Me) MarkAllNotificationsRead() error {
	_, err := m.send(http.MethodPost, "/me/notifications/read-all", nil, nil)
	return err
}

func checkWindow(limit, offset int) error {
	if limit != 0 && (limit < 1 || limit > 100) {
		return &InvoiceError{Message: "limit must be 1 to 100"}
	}
	if offset < 0 {
		return &InvoiceError{Message: "offset must be 0 or more"}
	}
	return nil
}
