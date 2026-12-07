package stackin

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stackin-io/stackin-go-sdk/br"
)

var (
	advanceKeyA = strings.Repeat("1", 44)
	advanceKeyB = strings.Repeat("2", 44)
)

func validPaymentLink() PaymentLink {
	return PaymentLink{TransactionID: "TX-001", Method: "17", ReceiverTaxID: "11.222.333/0001-81", PspTaxIDRoot: "1A2B3C4D"}
}

func brOf(item br.Product) map[string]any {
	product := item.ToDict()["product"].(map[string]any)
	group, _ := product["br"].(map[string]any)
	return group
}

func sentBr(t *testing.T, raw string) map[string]any {
	t.Helper()
	items := sentFields(t, raw)["items"].([]any)
	return items[0].(map[string]any)["product"].(map[string]any)["br"].(map[string]any)
}

func TestReformOrderFieldsOmittedWhenUnset(t *testing.T) {
	raw, _, err := captureIssue(t, nfeRequest(nfeItem()))
	if err != nil {
		t.Fatal(err)
	}
	body := sentFields(t, raw)

	for _, key := range []string{
		"supply_place_indicator", "advance_payment_keys", "issuer_ibs_cbs_regime",
		"issuer_suframa_registration", "payment_links",
	} {
		if _, ok := body[key]; ok {
			t.Errorf("%s sent without being set", key)
		}
	}
}

func TestReformOrderFieldsGoOutAsSnakeCase(t *testing.T) {
	req := nfeRequest(nfeItem())
	req.SupplyPlaceIndicator = "010101"
	req.AdvancePaymentKeys = []string{advanceKeyA, advanceKeyB}
	req.IssuerIbsCbsRegime = "2"
	req.IssuerSuframaRegistration = "123456789"
	req.PaymentLinks = []PaymentLink{validPaymentLink()}

	raw, _, err := captureIssue(t, req)
	if err != nil {
		t.Fatal(err)
	}
	body := sentFields(t, raw)

	want := map[string]any{
		"supply_place_indicator":      "010101",
		"advance_payment_keys":        []any{advanceKeyA, advanceKeyB},
		"issuer_ibs_cbs_regime":       "2",
		"issuer_suframa_registration": "123456789",
		"payment_links": []any{map[string]any{
			"transaction_id":  "TX-001",
			"method":          "17",
			"receiver_tax_id": "11.222.333/0001-81",
			"psp_tax_id_root": "1A2B3C4D",
		}},
	}
	for key, value := range want {
		if !reflect.DeepEqual(body[key], value) {
			t.Errorf("%s = %#v, want %#v", key, body[key], value)
		}
	}
}

func TestReformOrderFieldsAreRefusedBeforeTheCall(t *testing.T) {
	badLink := func(mutate func(*PaymentLink)) func(*IssueRequest) {
		return func(r *IssueRequest) {
			link := validPaymentLink()
			mutate(&link)
			r.PaymentLinks = []PaymentLink{link}
		}
	}
	cases := map[string]struct {
		mutate func(*IssueRequest)
		want   string
	}{
		"supply place short": {func(r *IssueRequest) { r.SupplyPlaceIndicator = "0101" }, "supply_place_indicator must be 6 digits"},
		"regime outside":     {func(r *IssueRequest) { r.IssuerIbsCbsRegime = "5" }, "issuer_ibs_cbs_regime must be 1, 2, 3 or 4"},
		"suframa short":      {func(r *IssueRequest) { r.IssuerSuframaRegistration = "1234567" }, "issuer_suframa_registration must be 8 or 9 digits"},
		"keys empty":         {func(r *IssueRequest) { r.AdvancePaymentKeys = []string{} }, "advance_payment_keys needs 1 to 99 entries"},
		"keys too many":      {func(r *IssueRequest) { r.AdvancePaymentKeys = make([]string, 100) }, "advance_payment_keys needs 1 to 99 entries"},
		"key malformed":      {func(r *IssueRequest) { r.AdvancePaymentKeys = []string{"123"} }, "advance_payment_keys[0] must be the 44-character"},
		"key twice":          {func(r *IssueRequest) { r.AdvancePaymentKeys = []string{advanceKeyA, advanceKeyA} }, "same key twice"},
		"links empty":        {func(r *IssueRequest) { r.PaymentLinks = []PaymentLink{} }, "payment_links needs 1 to 99 entries"},
		"link id short":      {badLink(func(l *PaymentLink) { l.TransactionID = "X" }), "transaction_id must be 2 to 35 characters"},
		"link id twice": {func(r *IssueRequest) {
			r.PaymentLinks = []PaymentLink{validPaymentLink(), validPaymentLink()}
		}, "same transaction_id twice"},
		"link method":   {badLink(func(l *PaymentLink) { l.Method = "1" }), "method must be a two-digit code"},
		"link receiver": {badLink(func(l *PaymentLink) { l.ReceiverTaxID = "123" }), "receiver_tax_id must be a 14-character CNPJ"},
		"link psp root": {badLink(func(l *PaymentLink) { l.PspTaxIDRoot = "abc" }), "psp_tax_id_root must be 8"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := nfeRequest(nfeItem())
			tc.mutate(&req)
			expectRefusal(t, req, tc.want)
		})
	}
}

func TestReformItemFieldsOmittedWhenUnset(t *testing.T) {
	group := brOf(nfeItem())

	for _, key := range []string{"simples_activity", "net_unit_price", "net_amount", "referenced_document"} {
		if _, ok := group[key]; ok {
			t.Errorf("%s sent without being set", key)
		}
	}
}

func TestReformItemFieldsGoOutUnderBr(t *testing.T) {
	item := nfeItem()
	item.SimplesActivity = ptr("90")
	item.NetUnitPrice = ptr(9.5)
	item.NetAmount = ptr(0.0)
	item.ReferencedDocument = &br.ReferencedDocument{AccessKey: advanceKeyA, ItemNumber: ptr(3)}

	raw, _, err := captureIssue(t, nfeRequest(item))
	if err != nil {
		t.Fatal(err)
	}
	group := sentBr(t, raw)

	want := map[string]any{
		"simples_activity":    "90",
		"net_unit_price":      9.5,
		"net_amount":          float64(0),
		"referenced_document": map[string]any{"access_key": advanceKeyA, "item_number": float64(3)},
	}
	for key, value := range want {
		if !reflect.DeepEqual(group[key], value) {
			t.Errorf("%s = %#v, want %#v", key, group[key], value)
		}
	}
}

func TestReferencedDocumentLeavesOutAnUnsetItemNumber(t *testing.T) {
	out, err := json.Marshal(br.ReferencedDocument{AccessKey: advanceKeyA})
	if err != nil {
		t.Fatal(err)
	}

	if string(out) != `{"access_key":"`+advanceKeyA+`"}` {
		t.Errorf("got %s", out)
	}
}

func TestReformItemFieldsAreRefusedBeforeTheCall(t *testing.T) {
	cases := map[string]struct {
		mutate func(*br.Product)
		want   string
	}{
		"activity":        {func(p *br.Product) { p.SimplesActivity = ptr("05") }, "simples_activity must be 01, 02, 03, 04 or 90"},
		"net price only":  {func(p *br.Product) { p.NetUnitPrice = ptr(1.0) }, "net_unit_price and net_amount go together"},
		"net amount only": {func(p *br.Product) { p.NetAmount = ptr(1.0) }, "net_unit_price and net_amount go together"},
		"net negative": {func(p *br.Product) {
			p.NetUnitPrice = ptr(-1.0)
			p.NetAmount = ptr(1.0)
		}, "net_unit_price can't be negative"},
		"document key": {func(p *br.Product) { p.ReferencedDocument = &br.ReferencedDocument{AccessKey: "1"} }, "referenced_document.access_key"},
		"document item": {func(p *br.Product) {
			p.ReferencedDocument = &br.ReferencedDocument{AccessKey: advanceKeyA, ItemNumber: ptr(991)}
		}, "referenced_document.item_number must be 1 to 990"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			item := nfeItem()
			tc.mutate(&item)
			expectRefusal(t, nfeRequest(item), tc.want)
		})
	}
}

func TestSimplesNationalGoesOutAndOmitsAnUnsetIbsRate(t *testing.T) {
	item := nfeItem()
	item.IbsCbs = &br.IbsCbs{
		CST: "000", Classification: "000001",
		SimplesNational: &br.IbsCbsSimplesNational{IbsRate: ptr(0.0), CbsRate: 0.9},
	}
	group := brOf(item)["ibs_cbs"].(map[string]any)

	want := map[string]any{"ibs_rate": 0.0, "cbs_rate": 0.9}
	if !reflect.DeepEqual(group["simples_national"], want) {
		t.Errorf("simples_national = %#v, want %#v", group["simples_national"], want)
	}
	for _, key := range []string{"rate_state", "rate_city", "rate_federal"} {
		if _, ok := group[key]; ok {
			t.Errorf("%s sent without being set", key)
		}
	}

	item.IbsCbs.SimplesNational.IbsRate = nil
	group = brOf(item)["ibs_cbs"].(map[string]any)
	if _, ok := group["simples_national"].(map[string]any)["ibs_rate"]; ok {
		t.Error("ibs_rate sent without being set")
	}
}

func TestSimplesNationalAndCondominiumOmittedWhenUnset(t *testing.T) {
	item := nfeItem()
	item.IbsCbs = &br.IbsCbs{CST: "000", Classification: "000001"}
	group := brOf(item)["ibs_cbs"].(map[string]any)

	for _, key := range []string{"simples_national", "condominium"} {
		if _, ok := group[key]; ok {
			t.Errorf("%s sent without being set", key)
		}
	}
}

func TestSimplesNationalRatesAreRefusedOutsideTheRange(t *testing.T) {
	item := nfeItem()
	item.IbsCbs = &br.IbsCbs{
		CST: "000", Classification: "000001",
		SimplesNational: &br.IbsCbsSimplesNational{CbsRate: 100.5},
	}
	expectRefusal(t, nfeRequest(item), "cbs_rate")

	item.IbsCbs.SimplesNational = &br.IbsCbsSimplesNational{IbsRate: ptr(-1.0), CbsRate: 1}
	expectRefusal(t, nfeRequest(item), "ibs_rate")
}

func condominiumLine(condominium *br.Condominium) br.Product {
	return serviceLine(func(p *br.Product) {
		p.IbsCbs = &br.IbsCbs{CST: "000", Classification: "000001", Condominium: condominium}
	})
}

func validCondominium() *br.Condominium {
	return &br.Condominium{
		OriginalDueDate: day(2026, time.December, 10),
		Charges: []br.CondominiumCharge{
			{Type: "01", Amount: 70, Details: []br.CondominiumChargeDetail{
				{Type: "001", Amount: 40.5},
				{Type: "999", Description: "Outros", Amount: 29.5},
			}},
			{Type: "99", Description: "Taxa extra", Amount: 30},
		},
		Discounts: []br.CondominiumDiscount{{Type: "2", Amount: 5, Description: "Pontualidade"}},
	}
}

func TestCondominiumGoesOutWithDecimalStrings(t *testing.T) {
	req := nfseRequest(nil)
	req.Items = []br.Product{condominiumLine(validCondominium())}

	raw, called, err := captureIssue(t, req)
	if err != nil || !called {
		t.Fatalf("called = %v, err = %v", called, err)
	}
	group := sentBr(t, raw)["ibs_cbs"].(map[string]any)

	want := map[string]any{
		"original_due_date": "2026-12-10",
		"charges": []any{
			map[string]any{"type": "01", "amount": "70", "details": []any{
				map[string]any{"type": "001", "amount": "40.5"},
				map[string]any{"type": "999", "description": "Outros", "amount": "29.5"},
			}},
			map[string]any{"type": "99", "description": "Taxa extra", "amount": "30"},
		},
		"discounts": []any{map[string]any{"type": "2", "amount": "5", "description": "Pontualidade"}},
	}
	if !reflect.DeepEqual(group["condominium"], want) {
		t.Errorf("condominium = %#v\nwant %#v", group["condominium"], want)
	}
}

func TestCondominiumLeavesOutUnsetDiscountsAndDetails(t *testing.T) {
	req := nfseRequest(nil)
	req.Items = []br.Product{condominiumLine(&br.Condominium{
		OriginalDueDate: day(2026, time.December, 10),
		Charges:         []br.CondominiumCharge{{Type: "02", Amount: 10}},
	})}

	raw, _, err := captureIssue(t, req)
	if err != nil {
		t.Fatal(err)
	}
	condominium := sentBr(t, raw)["ibs_cbs"].(map[string]any)["condominium"].(map[string]any)

	if _, ok := condominium["discounts"]; ok {
		t.Error("discounts sent without being set")
	}
	if _, ok := condominium["charges"].([]any)[0].(map[string]any)["details"]; ok {
		t.Error("details sent without being set")
	}
}

func TestCondominiumIsRefusedBeforeTheCall(t *testing.T) {
	cases := map[string]struct {
		mutate func(*br.Condominium)
		want   string
	}{
		"no due date":     {func(c *br.Condominium) { c.OriginalDueDate = time.Time{} }, "original_due_date is required"},
		"no charges":      {func(c *br.Condominium) { c.Charges = nil }, "charges takes 1 to 20 entries"},
		"too many":        {func(c *br.Condominium) { c.Charges = make([]br.CondominiumCharge, 21) }, "charges takes 1 to 20 entries"},
		"charge type":     {func(c *br.Condominium) { c.Charges[0].Type = "06" }, "type must be one of"},
		"99 no text":      {func(c *br.Condominium) { c.Charges[1].Description = "" }, "type 99 needs it"},
		"text no 99":      {func(c *br.Condominium) { c.Charges[0].Description = "x" }, "description with type 99 only"},
		"detail type":     {func(c *br.Condominium) { c.Charges[0].Details[0].Type = "037" }, "001 to 036 or 999"},
		"999 no text":     {func(c *br.Condominium) { c.Charges[0].Details[1].Description = "" }, "type 999 needs it"},
		"discount type":   {func(c *br.Condominium) { c.Discounts[0].Type = "3" }, "type must be one of"},
		"discount text":   {func(c *br.Condominium) { c.Discounts[0].Description = "" }, "description is required"},
		"empty discounts": {func(c *br.Condominium) { c.Discounts = []br.CondominiumDiscount{} }, "discounts takes 1 to 10 entries"},
		"amount places":   {func(c *br.Condominium) { c.Charges[1].Amount = 1.234 }, "at most 2 decimal places"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			condominium := validCondominium()
			tc.mutate(condominium)
			req := nfseRequest(nil)
			req.Items = []br.Product{condominiumLine(condominium)}
			expectRefusal(t, req, tc.want)
		})
	}
}

func baseTrade(mutate func(*br.ForeignTrade)) *br.ForeignTrade {
	trade := &br.ForeignTrade{
		ServiceMode: 1, Relationship: ptr(1), CurrencyCode: "220", ForeignAmount: 1,
		ProviderSupport: 1, RecipientSupport: 1, TemporaryGoods: 1,
	}
	mutate(trade)
	return trade
}

func TestForeignTradeHomologationFieldsGoOut(t *testing.T) {
	trade := baseTrade(func(t *br.ForeignTrade) {
		t.Relationship = ptr(0)
		t.ForeignAmount = 10.5
		t.TemporaryGoods = 3
		t.InvoiceNumber = "123"
		t.InvoiceAmount = ptr(0.0)
		t.ExportDue = "25BR0000012345"
		t.ExchangeContract = "9"
	})
	raw, _, err := captureIssue(t, nfseRequest(&br.NfseDetails{ForeignTrade: trade}))
	if err != nil {
		t.Fatal(err)
	}
	got := sentFields(t, raw)["nfse"].(map[string]any)["foreign_trade"].(map[string]any)

	want := map[string]any{
		"service_mode": float64(1), "relationship": float64(0), "currency_code": "220",
		"foreign_amount": "10.5", "provider_support": float64(1), "recipient_support": float64(1),
		"temporary_goods": float64(3), "invoice_number": "123", "invoice_amount": "0",
		"export_due": "25BR0000012345", "exchange_contract": "9",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("foreign_trade = %#v\nwant %#v", got, want)
	}
}

func TestForeignTradeHomologationFieldsOmittedWhenUnset(t *testing.T) {
	trade := baseTrade(func(*br.ForeignTrade) {})
	raw, _, err := captureIssue(t, nfseRequest(&br.NfseDetails{ForeignTrade: trade}))
	if err != nil {
		t.Fatal(err)
	}
	got := sentFields(t, raw)["nfse"].(map[string]any)["foreign_trade"].(map[string]any)

	for _, key := range []string{"invoice_number", "invoice_amount", "import_duimp", "export_due", "exchange_contract"} {
		if _, ok := got[key]; ok {
			t.Errorf("%s sent without being set", key)
		}
	}
}

func TestForeignTradeHomologationFieldsAreRefusedBeforeTheCall(t *testing.T) {
	cases := map[string]struct {
		mutate func(*br.ForeignTrade)
		want   string
	}{
		"invoice number": {func(t *br.ForeignTrade) { t.InvoiceNumber = "A1" }, "invoice_number must be 1 to 20 digits"},
		"invoice amount": {func(t *br.ForeignTrade) { t.InvoiceAmount = ptr(-1.0) }, "invoice_amount must be"},
		"duimp": {func(t *br.ForeignTrade) {
			t.TemporaryGoods = 2
			t.ImportDuimp = "123"
		}, "import_duimp must be 15 characters"},
		"due": {func(t *br.ForeignTrade) {
			t.TemporaryGoods = 3
			t.ExportDue = "123"
		}, "export_due must be 14 characters"},
		"exchange":      {func(t *br.ForeignTrade) { t.ExchangeContract = strings.Repeat("1", 21) }, "exchange_contract must be 1 to 20 digits"},
		"goods 1 duimp": {func(t *br.ForeignTrade) { t.ImportDuimp = strings.Repeat("A", 15) }, "temporary_goods 1 takes no"},
		"goods 1 due":   {func(t *br.ForeignTrade) { t.ExportDue = strings.Repeat("A", 14) }, "temporary_goods 1 takes no"},
		"goods 2 none":  {func(t *br.ForeignTrade) { t.TemporaryGoods = 2 }, "needs import_declaration or import_duimp"},
		"goods 3 none":  {func(t *br.ForeignTrade) { t.TemporaryGoods = 3 }, "needs export_registration or export_due"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			expectRefusal(t, nfseRequest(&br.NfseDetails{ForeignTrade: baseTrade(tc.mutate)}), tc.want)
		})
	}
}

func TestForeignTradeDuimpStandsInForTheImportDeclaration(t *testing.T) {
	trade := baseTrade(func(t *br.ForeignTrade) {
		t.TemporaryGoods = 2
		t.ImportDuimp = strings.Repeat("A", 15)
	})

	if _, called, err := captureIssue(t, nfseRequest(&br.NfseDetails{ForeignTrade: trade})); err != nil || !called {
		t.Fatalf("called = %v, err = %v", called, err)
	}
}

func TestForeignTradeAdjustmentGoesOutSignedAndAlone(t *testing.T) {
	for _, value := range []float64{-12.34, 5} {
		details := &br.NfseDetails{Deductions: &br.Deductions{ForeignTradeAdjustment: ptr(value)}}
		raw, called, err := captureIssue(t, nfseRequest(details))
		if err != nil || !called {
			t.Fatalf("called = %v, err = %v", called, err)
		}
		got := sentFields(t, raw)["nfse"].(map[string]any)["deductions"].(map[string]any)

		want := map[string]any{"foreign_trade_adjustment": br.DecimalString(value)}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("deductions = %#v, want %#v", got, want)
		}
	}
}

func TestForeignTradeAdjustmentOmittedWhenUnset(t *testing.T) {
	details := &br.NfseDetails{Deductions: &br.Deductions{Percent: ptr(10.0)}}
	raw, _, err := captureIssue(t, nfseRequest(details))
	if err != nil {
		t.Fatal(err)
	}
	got := sentFields(t, raw)["nfse"].(map[string]any)["deductions"].(map[string]any)

	if _, ok := got["foreign_trade_adjustment"]; ok {
		t.Error("foreign_trade_adjustment sent without being set")
	}
}

func TestForeignTradeAdjustmentIsRefusedBeforeTheCall(t *testing.T) {
	cases := map[string]struct {
		value float64
		want  string
	}{
		"zero":   {0, "foreign_trade_adjustment must not be zero"},
		"places": {1.234, "foreign_trade_adjustment must be"},
		"huge":   {1e16, "foreign_trade_adjustment must be"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			details := &br.NfseDetails{Deductions: &br.Deductions{ForeignTradeAdjustment: ptr(tc.value)}}
			expectRefusal(t, nfseRequest(details), tc.want)
		})
	}
}

func TestSaleTermsReadTheReformFieldsBack(t *testing.T) {
	detail := map[string]any{
		"result": map[string]any{
			"supply_place_indicator":      "010101",
			"advance_payment_keys":        []any{advanceKeyA},
			"issuer_ibs_cbs_regime":       "3",
			"issuer_suframa_registration": "12345678",
			"payment_links": []any{map[string]any{
				"transaction_id": "TX-001", "method": "17", "receiver_tax_id": "11222333000181", "psp_tax_id_root": "1A2B3C4D",
			}},
		},
	}
	terms, err := SaleTermsOf(detail)
	if err != nil {
		t.Fatal(err)
	}

	if terms.SupplyPlaceIndicator == nil || *terms.SupplyPlaceIndicator != "010101" {
		t.Errorf("SupplyPlaceIndicator = %v", terms.SupplyPlaceIndicator)
	}
	if !reflect.DeepEqual(terms.AdvancePaymentKeys, []string{advanceKeyA}) {
		t.Errorf("AdvancePaymentKeys = %v", terms.AdvancePaymentKeys)
	}
	if terms.IssuerIbsCbsRegime == nil || *terms.IssuerIbsCbsRegime != "3" {
		t.Errorf("IssuerIbsCbsRegime = %v", terms.IssuerIbsCbsRegime)
	}
	if terms.IssuerSuframaRegistration == nil || *terms.IssuerSuframaRegistration != "12345678" {
		t.Errorf("IssuerSuframaRegistration = %v", terms.IssuerSuframaRegistration)
	}
	if len(terms.PaymentLinks) != 1 || terms.PaymentLinks[0].PspTaxIDRoot != "1A2B3C4D" {
		t.Errorf("PaymentLinks = %v", terms.PaymentLinks)
	}
}

func TestSaleTermsLeaveTheReformFieldsEmptyWhenAbsent(t *testing.T) {
	terms, err := SaleTermsOf(map[string]any{"presence": "1"})
	if err != nil {
		t.Fatal(err)
	}

	if terms.SupplyPlaceIndicator != nil || terms.AdvancePaymentKeys != nil || terms.IssuerIbsCbsRegime != nil ||
		terms.IssuerSuframaRegistration != nil || terms.PaymentLinks != nil {
		t.Errorf("terms = %+v", terms)
	}
}
