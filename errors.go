package stackin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// APIError is any non-2xx answer. Detail is the human message. Code, Field,
// Retryable, DocumentID, SefazRejection, Expected and Received are filled
// from the body when it carries them and are zero (nil for Retryable)
// otherwise. A nil Retryable means the API did not say.
type APIError struct {
	StatusCode     int
	Detail         string
	Code           string
	Field          string
	Retryable      *bool
	DocumentID     string
	SefazRejection string
	Expected       string
	Received       string
	body           []byte
}

func (e *APIError) Error() string {
	return fmt.Sprintf("[%d] %s", e.StatusCode, e.Detail)
}

type ConnectionFailedError struct {
	Message string
}

func (e *ConnectionFailedError) Error() string {
	return e.Message
}

// CompanyRequiredError is the API's 422 company_required: the credential
// covers several companies and the request named none. Companies lists
// them; name one with WithCompany or ForCompany. Retrying the same request
// cannot succeed. errors.As still finds the *APIError inside.
type CompanyRequiredError struct {
	APIError
	Description string
	Companies   []AuthorizedCompany
}

func (e *CompanyRequiredError) Unwrap() error {
	return &e.APIError
}

// CompanyNotInScopeError is the API's 403 company_not_in_scope: the
// company named is not one this credential covers. Companies lists the
// ones it does. Retrying the same request cannot succeed. errors.As still
// finds the *APIError inside.
type CompanyNotInScopeError struct {
	APIError
	Description string
	Companies   []AuthorizedCompany
}

func (e *CompanyNotInScopeError) Unwrap() error {
	return &e.APIError
}

// InsufficientPermissionError is the API's 403 INSUFFICIENT_PERMISSION:
// the credential reaches the company but lacks the permission the call
// needs. Description reads "needs X, has Y, company=<id>". Retrying the
// same request cannot succeed. errors.As still finds the *APIError inside.
type InsufficientPermissionError struct {
	APIError
	Description string
}

func (e *InsufficientPermissionError) Unwrap() error {
	return &e.APIError
}

// ClientAlreadyExistsError is the API's 409 CLIENT_EXISTS: the company
// already has a client with this tax id or foreign id. ClientID names it,
// to read or reactivate instead of searching for it. errors.As still
// finds the *APIError inside.
type ClientAlreadyExistsError struct {
	APIError
	Message  string
	ClientID string
}

func (e *ClientAlreadyExistsError) Unwrap() error {
	return &e.APIError
}

// PaymentRequiredError is any 402: the plan's allowance is spent and
// neither an overage price nor the account credit covers the call. Detail
// says why. errors.As
// still finds the *APIError inside.
type PaymentRequiredError struct {
	APIError
}

func (e *PaymentRequiredError) Unwrap() error {
	return &e.APIError
}

// RateLimitedError is any 429. RetryAfter is the Retry-After header in
// seconds; without the header it is derived from RetryAt, and zero when
// neither is there. RetryAt and Code come from the body when it
// carries them: DISTRIBUTION_COOLDOWN is the SEFAZ's one-hour wait after
// a received-invoices read that found nothing more. errors.As still finds
// the *APIError inside.
type RateLimitedError struct {
	APIError
	Code       string
	RetryAfter int
	RetryAt    *time.Time
}

func (e *RateLimitedError) Unwrap() error {
	return &e.APIError
}

// ClientInactiveError is the API's 422 CLIENT_INACTIVE: the saved client
// named by ClientID is deactivated. Reactivate it, or issue without it.
// errors.As still finds the *APIError inside.
type ClientInactiveError struct {
	APIError
	Message  string
	ClientID string
}

func (e *ClientInactiveError) Unwrap() error {
	return &e.APIError
}

// ClientNotFoundError is the API's 404 CLIENT_NOT_FOUND: no saved client
// of this company has that id. errors.As still finds the *APIError inside.
type ClientNotFoundError struct {
	APIError
	Message  string
	ClientID string
}

func (e *ClientNotFoundError) Unwrap() error {
	return &e.APIError
}

// ItemAlreadyExistsError is the API's 409 ITEM_EXISTS: the company already
// has an item with this code or external reference (a deactivated item
// still holds its code). ItemID names it and Field is "code" or
// "external_reference". errors.As still finds the *APIError inside.
type ItemAlreadyExistsError struct {
	APIError
	Message string
	ItemID  string
	Field   string
}

func (e *ItemAlreadyExistsError) Unwrap() error {
	return &e.APIError
}

// ItemNotFoundError is the API's 404 ITEM_NOT_FOUND: no item of this
// company has that id, also the answer for another company's item.
// errors.As still finds the *APIError inside.
type ItemNotFoundError struct {
	APIError
	Message string
	ItemID  string
}

func (e *ItemNotFoundError) Unwrap() error {
	return &e.APIError
}

// ItemImageNotFoundError is the API's 404 ITEM_IMAGE_NOT_FOUND: the item has
// no image with that id. errors.As still finds the *APIError inside.
type ItemImageNotFoundError struct {
	APIError
	Message string
}

func (e *ItemImageNotFoundError) Unwrap() error {
	return &e.APIError
}

// ItemImageLimitReachedError is the API's 409 ITEM_IMAGE_LIMIT_REACHED: the
// item already holds the most images a gallery takes. errors.As still finds
// the *APIError inside.
type ItemImageLimitReachedError struct {
	APIError
	Message string
}

func (e *ItemImageLimitReachedError) Unwrap() error {
	return &e.APIError
}

// ItemImagesUnavailableError is the API's 503 ITEM_IMAGES_UNAVAILABLE:
// sending and removing images is off or the storage is unavailable. Images
// reports Enabled false while it is off. errors.As still finds the *APIError inside.
type ItemImagesUnavailableError struct {
	APIError
	Message string
}

func (e *ItemImagesUnavailableError) Unwrap() error {
	return &e.APIError
}

// ItemInactiveError is the API's 422 ITEM_INACTIVE: the catalog item named
// by ItemID is deactivated. Reactivate it, or issue without it. errors.As
// still finds the *APIError inside.
type ItemInactiveError struct {
	APIError
	Message string
	ItemID  string
}

func (e *ItemInactiveError) Unwrap() error {
	return &e.APIError
}

// ItemKindMismatchError is the API's 422 ITEM_KIND_MISMATCH: a service
// item on an NF-e or a product item on an NFS-e. Index is the line.
// errors.As still finds the *APIError inside.
type ItemKindMismatchError struct {
	APIError
	Message string
	ItemID  string
	Index   int
}

func (e *ItemKindMismatchError) Unwrap() error {
	return &e.APIError
}

// ItemTaxRequiredError is the API's 422 ITEM_TAX_REQUIRED: the item's tax
// situation needs an ICMS base and rate the catalog does not keep, so the
// line at Index must send its own tax. errors.As still finds the
// *APIError inside.
type ItemTaxRequiredError struct {
	APIError
	Message string
	ItemID  string
	Index   int
}

func (e *ItemTaxRequiredError) Unwrap() error {
	return &e.APIError
}

// ItemTaxRegimeMismatchError is the API's 422 ITEM_TAX_REGIME_MISMATCH: the
// item's CST/CSOSN does not fit the company's tax regime (a CSOSN is for
// Simples Nacional, a CST for the rest), or is not allowed on an export
// CFOP. Send the line's own Tax, or fix the item. Index is the line.
// errors.As still finds the *APIError inside.
type ItemTaxRegimeMismatchError struct {
	APIError
	Message string
	ItemID  string
	Index   int
}

func (e *ItemTaxRegimeMismatchError) Unwrap() error {
	return &e.APIError
}

type companyErrorDetail struct {
	Error       string              `json:"error"`
	Code        string              `json:"code"`
	Description string              `json:"error_description"`
	Companies   []AuthorizedCompany `json:"companies"`
	Message     string              `json:"message"`
	ClientID    string              `json:"client_id"`
	ItemID      string              `json:"item_id"`
	Field       string              `json:"field"`
	Index       int                 `json:"index"`
}

type rateLimitBody struct {
	Code    string `json:"code"`
	RetryAt string `json:"retry_at"`
}

type errorFields struct {
	Code           string `json:"code"`
	Field          string `json:"field"`
	Message        string `json:"message"`
	SefazRejection string `json:"sefaz_rejection"`
	Expected       string `json:"expected"`
	Received       string `json:"received"`
}

type errorBlock struct {
	Code       string `json:"code"`
	Retryable  *bool  `json:"retryable"`
	DocumentID string `json:"document_id"`
}

type errorBody struct {
	Code  string          `json:"code"`
	Error json.RawMessage `json:"error"`
}

func (e *APIError) fill(raw json.RawMessage, body []byte) {
	var top errorBody
	if len(body) > 0 {
		_ = json.Unmarshal(body, &top)
	}
	e.body = body
	e.Code = top.Code

	var block errorBlock
	if len(top.Error) > 0 && json.Unmarshal(top.Error, &block) == nil {
		if block.Code != "" {
			e.Code = block.Code
		}
		e.Retryable = block.Retryable
		e.DocumentID = block.DocumentID
	}

	var detail errorFields
	if len(raw) > 0 && raw[0] == '{' {
		_ = json.Unmarshal(raw, &detail)
		if detail.Code != "" {
			e.Code = detail.Code
		}
		e.Field = detail.Field
		e.SefazRejection = detail.SefazRejection
		e.Expected = detail.Expected
		e.Received = detail.Received
		if detail.Message != "" {
			e.Detail = detail.Message
		}
	}
}

func newAPIError(status int, detail string, raw json.RawMessage, body []byte, header http.Header) error {
	base := APIError{StatusCode: status, Detail: detail}
	base.fill(raw, body)

	switch status {
	case http.StatusPaymentRequired:
		return &PaymentRequiredError{APIError: base}
	case http.StatusTooManyRequests:
		return newRateLimitedError(base, raw, body, header)
	}

	var parsed companyErrorDetail
	if len(raw) == 0 || json.Unmarshal(raw, &parsed) != nil {
		return &base
	}

	switch {
	case status == http.StatusUnprocessableEntity && parsed.Error == "company_required":
		return &CompanyRequiredError{APIError: base, Description: parsed.Description, Companies: parsed.Companies}
	case status == http.StatusForbidden && parsed.Error == "company_not_in_scope":
		return &CompanyNotInScopeError{APIError: base, Description: parsed.Description, Companies: parsed.Companies}
	case status == http.StatusForbidden && parsed.Code == "INSUFFICIENT_PERMISSION":
		return &InsufficientPermissionError{APIError: base, Description: parsed.Description}
	case status == http.StatusConflict && parsed.Code == "CLIENT_EXISTS":
		return &ClientAlreadyExistsError{APIError: base, Message: parsed.Message, ClientID: parsed.ClientID}
	case status == http.StatusUnprocessableEntity && parsed.Code == "CLIENT_INACTIVE":
		return &ClientInactiveError{APIError: base, Message: parsed.Message, ClientID: parsed.ClientID}
	case status == http.StatusNotFound && parsed.Code == "CLIENT_NOT_FOUND":
		return &ClientNotFoundError{APIError: base, Message: parsed.Message, ClientID: parsed.ClientID}
	case status == http.StatusConflict && parsed.Code == "ITEM_EXISTS":
		return &ItemAlreadyExistsError{APIError: base, Message: parsed.Message, ItemID: parsed.ItemID, Field: parsed.Field}
	case status == http.StatusNotFound && parsed.Code == "ITEM_NOT_FOUND":
		return &ItemNotFoundError{APIError: base, Message: parsed.Message, ItemID: parsed.ItemID}
	case status == http.StatusNotFound && parsed.Code == "ITEM_IMAGE_NOT_FOUND":
		return &ItemImageNotFoundError{APIError: base, Message: parsed.Message}
	case status == http.StatusConflict && parsed.Code == "ITEM_IMAGE_LIMIT_REACHED":
		return &ItemImageLimitReachedError{APIError: base, Message: parsed.Message}
	case status == http.StatusServiceUnavailable && parsed.Code == "ITEM_IMAGES_UNAVAILABLE":
		return &ItemImagesUnavailableError{APIError: base, Message: parsed.Message}
	case status == http.StatusUnprocessableEntity && parsed.Code == "ITEM_INACTIVE":
		return &ItemInactiveError{APIError: base, Message: parsed.Message, ItemID: parsed.ItemID}
	case status == http.StatusUnprocessableEntity && parsed.Code == "ITEM_KIND_MISMATCH":
		return &ItemKindMismatchError{APIError: base, Message: parsed.Message, ItemID: parsed.ItemID, Index: parsed.Index}
	case status == http.StatusUnprocessableEntity && parsed.Code == "ITEM_TAX_REGIME_MISMATCH":
		return &ItemTaxRegimeMismatchError{APIError: base, Message: parsed.Message, ItemID: parsed.ItemID, Index: parsed.Index}
	case status == http.StatusUnprocessableEntity && parsed.Code == "ITEM_TAX_REQUIRED":
		return &ItemTaxRequiredError{APIError: base, Message: parsed.Message, ItemID: parsed.ItemID, Index: parsed.Index}
	}
	return &base
}

func newRateLimitedError(base APIError, raw json.RawMessage, body []byte, header http.Header) *RateLimitedError {
	limited := &RateLimitedError{APIError: base, RetryAfter: parseRetryAfter(header.Get("Retry-After"))}

	var fields rateLimitBody
	if len(body) > 0 {
		_ = json.Unmarshal(body, &fields)
	}
	if fields.Code == "" && fields.RetryAt == "" && len(raw) > 0 {
		_ = json.Unmarshal(raw, &fields)
	}

	limited.Code = fields.Code
	if at, ok := parseAPITime(fields.RetryAt); ok {
		limited.RetryAt = &at
		if limited.RetryAfter == 0 {
			if wait := int(time.Until(at).Seconds()); wait > 0 {
				limited.RetryAfter = wait
			}
		}
	}
	return limited
}

func parseRetryAfter(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return seconds
	}
	if at, err := http.ParseTime(value); err == nil {
		if wait := int(time.Until(at).Seconds()); wait > 0 {
			return wait
		}
	}
	return 0
}
