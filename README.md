<div align="center">

<img alt="stackin Go SDK for NF-e and NFS-e" src="https://raw.githubusercontent.com/stackin-io/stackin-go-sdk/main/docs/assets/stackin.png" width="120" />

**Integrate once. Issue everywhere.**

[![Go](https://img.shields.io/badge/go-1.21%2B-blue?style=flat-square)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/stackin-io/stackin-go-sdk.svg)](https://pkg.go.dev/github.com/stackin-io/stackin-go-sdk)
[![License](https://img.shields.io/badge/license-MIT-informational?style=flat-square)](https://github.com/stackin-io/stackin-go-sdk)

[stackin API reference for NF-e and NFS-e](https://docs.stackin.io) · [Go SDK guide for NF-e and NFS-e](https://docs.stackin.io/blog/go-sdk)

</div>

---

# stackin — Go SDK for NF-e and NFS-e (nota fiscal eletrônica)

Official Go SDK for the stackin API: issue, consult, cancel, correct and reissue Brazilian electronic invoices — NF-e (nota fiscal eletrônica, authorized by the SEFAZ) and NFS-e (nota fiscal de serviço eletrônica) — with IBS/CBS tax reform fields and simulation. A handful of business fields, nothing about certificates, XML, XSD, signing or SOAP. The API resolves all of that from the issuer's own configuration, identified by `api_key`.

> **Em português:** SDK Go (Golang) para emitir NF-e e NFS-e com uma única chave de API, sem lidar com certificado digital, XML, assinatura ou SOAP. Emita, consulte, cancele e corrija notas fiscais eletrônicas, e use os campos e a simulação de IBS e CBS da reforma tributária. Instalação: `go get github.com/stackin-io/stackin-go-sdk`.

**One struct, `Invoice`** — `Issue()`/`Consult()`/`Cancel()`/`Reissue()`/`Correct()`/`Invalidate()`/`Pdf()`/`History()`/`Submissions()`/`Received()`/`SyncReceived()`/`Manifest()`/`Usage()`/`Readiness()`/`Rejection()`/`Stats()`/`Classify()`/`Invalidations()`, nothing else to instantiate. Each line item is a `br.Product` — `Description`/`Amount` apply to any document type, `NCM`/`CFOP` (plus everything else on `Product`: `CEST`, tax groups, presumed credits...) are Brazil-specific and required per item for NFE, ignored for NFSE.

## What a line item is worth

`UnitPrice` is the price of **one unit**. `Amount` is the **gross total of
the line's products**, before discount, freight, insurance and other
expenses. Send either; sending both asserts that they agree.

```go
price := 120.00

// More than one unit — the note's line is 2 x 120.00 = 240.00
br.Product{Description: "Teclado", Quantity: 2, UnitPrice: &price, Unit: "UN"}

// Legacy: Amount alone still means the line's gross total
br.Product{Description: "Servico", Quantity: 3, Amount: 150.00}
```

Amounts that do not add up are refused before the authorizer sees them,
with a `422` naming the line and both numbers (`ITEM_TOTAL_MISMATCH`).

### Migrating

```text
Before:  Quantity: 3, Amount: 150.00
After:   Quantity: 3, UnitPrice: &price   // price := 50.00
```

Nothing has to migrate. `Amount` keeps the meaning it always had and is
not deprecated in this release.

## Install

```bash
go get github.com/stackin-io/stackin-go-sdk
```

## Usage

Get an `api_key` from the [stackin dashboard](https://app.stackin.io) — select the issuing company, then Management → Integrations → API keys (context `sdk`). One key per issuing company, shown once at creation. The API resolves the issuer (CNPJ, state, address, certificate, environment) entirely from it; nothing about the issuer is ever passed on a call.

```go
package main

import (
	"fmt"

	stackin "github.com/stackin-io/stackin-go-sdk"
	"github.com/stackin-io/stackin-go-sdk/br"
)

func main() {
	client := stackin.NewInvoice(stackin.WithAPIKey("COMPANY_API_KEY"))

	invoice, err := client.Issue(stackin.IssueRequest{
		DocumentType: stackin.NFSE,
		ClientName:   "John Doe",
		TaxID:        "00000000000",
		Items: []br.Product{
			{Description: "Software development", UnitPrice: ptr(5000.00)},
		},
	})

	status, err := client.Consult("ACCESS_KEY...", stackin.NFSE)
	_, err = client.Cancel("ACCESS_KEY...", stackin.NFSE, "Typo")

	ncm, cfop := "84713012", "5102"
	invoice, err = client.Issue(stackin.IssueRequest{
		DocumentType: stackin.NFE,
		ClientName:   "Buyer Company Ltd",
		TaxID:        "11111111111111",
		Items: []br.Product{
			{Description: "Test product", Amount: 100.00, NCM: &ncm, CFOP: &cfop},
		},
		RecipientAddress: &stackin.Address{
			Street:       "Avenida Atlantica",
			Number:       "500",
			Neighborhood: "Copacabana",
			City:         "Rio de Janeiro",
			State:        "RJ",
			ZipCode:      "22010000",
		},
		ExternalReference: "order-1234",
	})
	// The PDF, as raw bytes, drawn by the API from the authorized XML: the
	// DANFE for an NF-e, the DANFSe for an NFS-e. The XML stays the legally
	// valid document.
	document, err := client.Pdf("ACCESS_KEY...", stackin.NFSE)
	err = os.WriteFile("nota.pdf", document, 0o644)

	_ = status
	fmt.Println(invoice, err)
}
```

`ExternalReference` is your own id for the document — an order number, a ticket. It is sent as `external_reference` (left out when empty), stored as sent (at most 255 characters), returned on every read and webhook, and `History(stackin.HistoryQuery{ExternalReference: "order-1234"})` finds the document by it (exact match).

`RecipientAddress` is an `Address` — the buyer's address, **required for NFE**. On NFE `Street`, `Number`, `Neighborhood`, `City`, `State` and `ZipCode` are required: it becomes `enderDest` on the wire and the SEFAZ rejects a partial one. `CityCode` (the 7-digit IBGE municipality code) may be left out — the API resolves it from `City` and `State`, and answers `CITY_NOT_FOUND` (422) when it cannot; send it yourself when the name is ambiguous. `State` is also what resolves `idDest` — a buyer in another state is emitted as an interstate operation automatically. On NFSE it is the tomador's address: optional, except when any item has `TaxRetained` (the tomador withholds the ISSQN), where it is required with every field except `CityCode`. A missing or incomplete NFE address, or a missing or incomplete one on an NFSE with a retained item, returns an `*InvoiceError` locally, before the request goes out.

### Discount, emission date, purpose and buyers abroad

Optional since API v0.8–v0.9. Each is left out of the body when unset, so a call that does not use them sends exactly what it sent before.

```go
issuedAt := time.Date(2026, 11, 14, 9, 30, 0, 0, time.FixedZone("BRT", -3*60*60))
discount := 25.00

invoice, err := client.Issue(stackin.IssueRequest{
	DocumentType:     stackin.NFE,
	ClientName:       "Buyer Company Ltd",
	TaxID:            "11111111111111",
	Items:            items,
	RecipientAddress: address,
	Discount:         &discount,
	IssuedAt:         &issuedAt,
	Purpose:          stackin.PurposeReturn,
	Direction:        stackin.DirectionIn,
	ReferencedKeys:   []string{"35261111111111111111550010000000011000000010"},
})
```

| Field | Sent as | What it is |
|---|---|---|
| `Discount *float64` | `discount` (decimal string) | A discount on the whole document, in BRL, zero or more. The API spreads it over the lines. |
| `IssuedAt *time.Time` | `issued_at` | The emission moment, RFC 3339 in the offset of the `time.Time`'s own `Location` (`2026-11-14T09:30:00-03:00`; UTC goes out as `Z`). NF-e: at most 30 days back and 5 minutes ahead; NFS-e: never ahead. Defaults to now. |
| `Purpose` | `purpose` | NF-e only: `PurposeNormal` (the default), `PurposeComplementary`, `PurposeAdjustment` or `PurposeReturn`. |
| `Direction` | `direction` | NF-e only: `DirectionOut` (the default) or `DirectionIn`, an incoming NF-e the company issues itself, such as a sale returned by the buyer. |
| `ReferencedKeys []string` | `referenced_keys` | NF-e only: the 44-character access keys of the NF-e, NFC-e or CF-e this one refers to. Required for `PurposeComplementary` and, but for a few CFOPs, `PurposeReturn`. |
| `ForeignID string` | `foreign_id` | The document of a buyer abroad (idEstrangeiro, 5 to 20 characters). |
| `Export *Export` | `export` | Where the goods leave Brazil: `ExitState` (a Brazilian state, never `EX`), `Place` and an optional `DispatchPlace`. Required for an outgoing NF-e to a buyer abroad. |

A buyer abroad is a `RecipientAddress` with `State: stackin.AbroadState` (`"EX"`), NF-e only. `ZipCode` and `CityCode` may be left out; `CountryCode` (the BACEN code, 1 to 4 digits, never 1058) is required and `CountryName` names it. `TaxID` is left empty and the SDK does not send it:

```go
invoice, err = client.Issue(stackin.IssueRequest{
	DocumentType: stackin.NFE,
	ClientName:   "Globex Corporation",
	ForeignID:    "P1234567",
	Items:        items,
	RecipientAddress: &stackin.Address{
		Street: "Fifth Avenue", Number: "350", Neighborhood: "Midtown",
		City: "New York", State: stackin.AbroadState,
		CountryCode: "2496", CountryName: "Estados Unidos",
	},
	Export: &stackin.Export{ExitState: "SP", Place: "Porto de Santos"},
})
```

The SDK does not check the BACEN code's check digit: the official table has countries whose digit does not close.

An item on a fuel CFOP carries the fuel group (`comb`) as `br.Fuel`, sent under the item's `fuel` key. `AnpCode` (cProdANP, 9 digits), `AnpDescription` and `ConsumerState` are required; `GlpPercent`, `NaturalGasNationalPercent`, `NaturalGasImportedPercent`, `StartingValue`, `Codif`, `TemperatureQuantity` and `BiodieselPercent` are sent only when set. The groups it does not cover (CIDE, encerrante, origComb) still go through `ExtraGroups["comb"]` — one or the other, never both.

```go
biodiesel := 14.0
item := br.Product{
	Description: "Oleo diesel B S10", Amount: 6200.00, NCM: &ncm, CFOP: &cfop,
	Fuel: &br.Fuel{
		AnpCode: "820101034", AnpDescription: "OLEO DIESEL B S10",
		ConsumerState: "SP", BiodieselPercent: &biodiesel,
	},
}
```

An item's IBS/CBS group (Reforma Tributária) is `br.IbsCbs`, sent under the item's `br.ibs_cbs` key. Every field except `CST` and `Classification` (cClassTrib) is sent only when set.

- **On an NF-e** send `RateState`, `RateCity` and `RateFederal` (percent, 0–100), plus `Base`, `ReductionIbs` and `ReductionCbs` when they apply. `ReductionIbs` is the IBS pRedAliq (state and municipality) and `ReductionCbs` the CBS pRedAliq, both in percent: the cClassTrib's `pRedIBS` and `pRedCBS` in the official classification table. The API asks for the reductions on CST 011, 200 and 515 and refuses them on any other.
- **On an NFS-e** send only `CST`, `Classification` and `OperationIndicator` (cIndOp, 6 digits). The API mandates `OperationIndicator` on a production NFS-e and refuses the rates there. An ME/EPP also needs `SimplesApuracaoIbsCbs` 3 on the company (`Company.Update`, below) for the NFS-e group.

Which fields each document type takes is the API's rule, not the SDK's: the SDK sends what is set and the API answers by name.

```go
reduction := 60.0
state, city, federal := 0.1, 0.0, 0.9
nfeItem := br.Product{
	Description: "Medicamento", Amount: 100.00, NCM: &ncm, CFOP: &cfop,
	IbsCbs: &br.IbsCbs{
		CST: "200", Classification: "200009",
		RateState: &state, RateCity: &city, RateFederal: &federal,
		ReductionIbs: &reduction, ReductionCbs: &reduction,
	},
}

indicator := "100301"
nfseItem := br.Product{
	Description: "Consultoria", Amount: 100.00,
	IbsCbs: &br.IbsCbs{CST: "000", Classification: "000001", OperationIndicator: &indicator},
}
```

**Breaking since v0.23.0:** `RateState`, `RateCity` and `RateFederal` are `*float64`, like `ReductionIbs`, so a group can leave them out (an NFS-e) and still send a real `0` (an NF-e with `RateCity` 0). A `float64` field cannot say both. Existing code that assigned a value must take its address:

```text
Before:  IbsCbs{RateState: 0.1, RateCity: 0, RateFederal: 0.9}
After:   state, city, federal := 0.1, 0.0, 0.9
         IbsCbs{RateState: &state, RateCity: &city, RateFederal: &federal}
```

NF-e sale terms (all optional, NF-e only, sent only when set): `Presence` (`"0"`-`"5"`, `"9"`), `Intermediary`, `Transport`, `Payments` and `Change`. `Product.NetWeight` and `GrossWeight` are one unit's kg. Pointers (`TransportVolume.Quantity *int`, the weights and `Change *float64`) let a real `0` go out; `Payment.Amount` is always sent. `Transport.Carrier` (`*stackin.Carrier`: `TaxID` CNPJ or CPF, `Name`, `StateRegistration`, `Address`, `City`, `State`, every field optional) names the transporter; a nil one is left out, and the API refuses an empty `Carrier`, an IE without `State`, a carrier with `FreightMode` `"9"`, and a carrier that is not the sender (mode `"3"`) or the receiver (mode `"4"`). A nil `Transport.Volumes` is left out and an empty non-nil one is sent as `[]`. The SDK checks only the code sets of `Presence` and `FreightMode`, a two-digit `Method`, `Description` on method `"99"`, weights of at least 0 (volume weights at most 3 decimal places, `Payment.Amount` and `Change` at most 2), 1 to 100 payments (an empty non-nil `Payments` is refused) and a 2-60 character `Intermediary.Identifier`; the fiscal rules are the API's. `Reissue` takes none of them: it reuses the stored terms, and `SaleTermsOf(detail)` reads them back.

```go
zero := 0.0
inv.Issue(stackin.IssueRequest{ /* ... */
	Presence:     "2",
	Intermediary: &stackin.Intermediary{TaxID: "11222333000181", Identifier: "loja-1"},
	Transport: &stackin.Transport{
		FreightMode: "0",
		Carrier: &stackin.Carrier{
			TaxID: "11222333000181", Name: "Transportes Exemplo Ltda", StateRegistration: "251234567",
			Address: "Rua das Cargas, 100, Centro", City: "Joinville", State: "SC",
		},
		Volumes: []stackin.TransportVolume{{Species: "CAIXA", NetWeight: &zero}},
	},
	Payments:     []stackin.Payment{{Method: "17", Amount: 100}},
	Change:       &zero,
})
```

NF-e reform fields (all optional, NF-e only, left out when unset). On the request: `AdvancePaymentKeys` (1 to 99 NF-e access keys, none twice), `IssuerIbsCbsRegime` (`"1"` to `"4"`), `IssuerSuframaRegistration` (8 or 9 digits) and `PaymentLinks` (1 to 99 `PaymentLink`: `TransactionID` of 2 to 35 characters and unique, a two-digit `Method`, `ReceiverTaxID` and `PspTaxIDRoot`). On a line (`br.Product`): `SimplesActivity` (`"01"`, `"02"`, `"03"`, `"04"` or `"90"`), `NetUnitPrice` and `NetAmount` (sent together), `ReferencedDocument` (`AccessKey` of 44 characters and an optional `ItemNumber` from 1 to 990) and, on `IbsCbs`, `SimplesNational` (`CbsRate` and an optional `IbsRate`, in percent; send it without the three rates for a CRT 1 issuer with no regular regime). `IssuerIbsCbsRegime`, `PaymentLinks`, `SimplesActivity`, `NetUnitPrice`, `NetAmount` and `SimplesNational` are refused by the API in production before 2026-12-14 with `FIELD_NOT_IN_PRODUCTION_YET`; homologation takes them now. The SDK checks the shapes above; which issuer takes which value (CRT, regime, the rate table), the access-key check digits, the CNPJ check digits and the `net_amount` arithmetic are the API's. `SaleTermsOf(detail)` reads the request fields back.

`SupplyPlaceIndicator` (cIndOp) is reserved: leave it out. The API accepts no value on an NF-e today, because the only two codes the national table allows there, `010104` and `010105`, need the `retirada` group, which the API does not write; any other code answers `SUPPLY_PLACE_NOT_ALLOWED_IN_NFE`.

```go
inv.Issue(stackin.IssueRequest{ /* ... */
	IssuerIbsCbsRegime: "2",
	PaymentLinks: []stackin.PaymentLink{{
		TransactionID: "TX-001", Method: "17", ReceiverTaxID: "11222333000181", PspTaxIDRoot: "11222333",
	}},
	Items: []br.Product{{
		/* ... */
		SimplesActivity: ptr("01"),
		NetUnitPrice:    ptr(9.5),
		NetAmount:       ptr(95.0),
		IbsCbs: &br.IbsCbs{
			CST: "000", Classification: "000001",
			RateState: ptr(0.1), RateCity: ptr(0.0), RateFederal: ptr(0.9),
			SimplesNational: &br.IbsCbsSimplesNational{IbsRate: ptr(0.1), CbsRate: 0.9},
		},
	}},
})
```

Catalog items take `NetWeight`, `GrossWeight`, `IbsCbsCST`, `IbsCbsClass` and `NBS` (`ItemFields` and `ItemChanges`). Catalog weights are checked for at least 0 and at most 6 decimal places. `ItemChanges.ClearNetWeight` and `ClearGrossWeight` send null to clear a weight.

`Contingency` — NF-e only: `true` sends the document through the UF's contingency authorizer (SVC-AN or SVC-RS, `tpEmis` 6/7) for when its own is down. Left `false`, nothing is sent:

```go
inv.Issue(stackin.IssueRequest{ /* ... */ Contingency: true})
```

With `Contingency` it also takes `ContingencyStartedAt` (a `*time.Time`, sent as RFC 3339 in its own offset and written as `dhCont`; defaults to the emission moment, and may not be later than it) and `ContingencyReason` (15 to 256 characters, written as `xJust`; the API has a default reason). Both are left out when unset, and the API refuses either one without `Contingency`:

```go
startedAt := time.Date(2026, 11, 25, 9, 0, 0, 0, time.FixedZone("BRT", -3*60*60))
inv.Issue(stackin.IssueRequest{ /* ... */
	Contingency:          true,
	ContingencyStartedAt: &startedAt,
	ContingencyReason:    "SEFAZ authorizer unavailable since 09:00",
})
```

The fiscal rules about these fields — the emission window, which purpose needs a referenced key, an export group on a note to Brazil — are the API's, and it answers them by name.

### NBS code on an NFS-e

`br.Product.NBS` is the NBS code of the service (cNBS), nine digits or dotted (`1.1502.10.00`). It sits on the line beside `ServiceCode`, NFS-e only, and is left out when empty. The API requires it on a line that carries `IbsCbs` (`422 NBS_REQUIRED`) and refuses an unknown code (`422 NBS_UNKNOWN`); both come back as the ordinary `*APIError`. Catalog items take it too: `ItemFields.NBS` and `ItemChanges.NBS` (pointing at `""` clears it).

```go
inv.Issue(stackin.IssueRequest{
	DocumentType: stackin.NFSE,
	// ...
	Items: []br.Product{{Description: "Consultoria", UnitPrice: ptr(1500.00), ServiceCode: ptr("17.01"), NBS: "1.1502.10.00"}},
})
```

`FiscalReference.NBSSuggestions` (`GET /service-codes/{service_code}/nbs`) lists the NBS codes NFS-e Anexo VIII pairs with a service code, in any form `ServiceCode` takes (`1.07`, `01.07.00`, `010700`). Each row also carries the `OperationIndicator` (cIndOp) and `IbsCbsClassification` (cClassTrib) the annex pairs with that NBS. When the official cClassTrib table has them, a row also carries `ClassificationCST` (for `IbsCbs.CST`), `ReductionIBS` and `ReductionCBS` (percent reductions, `*float64`), `LegalReference` (the LC 214/2025 article), `Incidence` (where Anexo VIII says the IBS is due) and `OperationVariants`, the cIndOp for the same operation when it is not onerous or the acquirer is abroad, keyed `onerous_domestic`, `onerous_abroad`, `free_domestic` and `free_abroad`; each is `nil` when the table gives none. They are suggestions only: nothing is written into a document unless you send them as `Product.NBS` and on `Product.IbsCbs`. A code the route cannot read is an `*APIError` 422.

```go
reference := stackin.NewFiscalReference(stackin.WithAPIKey(os.Getenv("STACKIN_API_KEY")))
found, err := reference.NBSSuggestions("1.07")
for _, row := range found.Suggestions {
	fmt.Println(row.NBS, *row.OperationIndicator, *row.IbsCbsClassification)
	if row.ClassificationCST != nil && row.ReductionIBS != nil {
		fmt.Println(*row.ClassificationCST, *row.ReductionIBS)
	}
	fmt.Println(row.OperationVariants["free_abroad"])
}
```

### NFS-e fields of the DPS

All optional, NFS-e only (the API refuses them on an NF-e), and left out of the request when unset. Decimals are `float64` and go out as decimal strings; dates are `time.Time` and go out as `YYYY-MM-DD`.

- On a line (`br.Product`): `NBS`, `ConditionalDiscount` (BRL, above 0), `MunicipalServiceCode` (3 digits; refused for an MEI) and `InternalCode` (up to 20 letters or digits). `IbsCbs` also takes `PersonalUse`, `Government`, `ReferencedNfse`, `Recipient`, `RealEstate`, `MovableGoods`, `RegularTaxation`, `Deferral`, `PresumedCredit` and `Condominium` (condominios, for cTribNac 99.05: `OriginalDueDate`, `Charges` with optional `Details`, `Discounts`).
- On the request: `RecipientMunicipalRegistration` (up to 15 letters or digits, masks dropped), `ForeignIDMissingReason` (1 or 2) and, on `RecipientAddress`, `Complement` and, for a tomador abroad, `CountryISO2`, `PostalCode` and `Province`.
- `IssueRequest.Nfse` (`*br.NfseDetails`): `ApproximateTaxes`, `CompetenceDate`, `ServiceCityCode` or `ServiceCountryCode`, `Iss`, `Federal`, `Deductions`, `Substitution`, `Construction`, `Event`, `References`, `Provider` (`NfseProvider`: `Caepf` of 14 digits, `Phone`, `Email`), `RecipientCaepf` (14 digits), `Intermediary` and `ForeignTrade`. `ForeignTrade` also takes `InvoiceNumber`, `InvoiceAmount`, `ImportDuimp`, `ExportDue` and `ExchangeContract`, and `Deductions` takes `ForeignTradeAdjustment` (signed, never 0, only with taxation export, and it may be sent alone). `Condominium`, those `ForeignTrade` fields and `ForeignTradeAdjustment` are for the homologation layout (NT 009) only: production refuses them with `IBS_CBS_FIELD_LAYOUT_UNSUPPORTED`, `FOREIGN_TRADE_FIELD_LAYOUT_UNSUPPORTED` and `DEDUCTIONS_LAYOUT_UNSUPPORTED`. With `TemporaryGoods` 2, `ImportDuimp` stands in for `ImportDeclaration`, and with 3 `ExportDue` stands in for `ExportRegistration`. A deduction document also takes `OtherDfe` (`Key` up to 50 characters, `Description`) as one of its identifications; the API reads it on the homologation layout only.

```go
inv.Issue(stackin.IssueRequest{
	DocumentType: stackin.NFSE,
	// ...
	Nfse: &br.NfseDetails{
		CompetenceDate:  time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
		ServiceCityCode: "3550308",
		ApproximateTaxes: &br.ApproximateTaxes{
			FederalPercent: ptr(13.45), StatePercent: ptr(0.0), MunicipalPercent: ptr(2.0),
		},
		Iss: &br.IssDetails{Rate: ptr(2.5), Retention: "tomador"},
	},
})
```

The API refuses some groups for an MEI: `Deductions` (`DEDUCTIONS_NOT_FOR_MEI`), `Federal` (`FEDERAL_TAXES_NOT_FOR_MEI`), `Iss.Rate`, a retention and `MunicipalServiceCode`. An NFS-e takes one line: more than one is a 422 `NFSE_SINGLE_ITEM`. Findings the API lets through come back in the `warnings` of the result: `APPROXIMATE_TAXES_MISSING`, `IBS_CBS_RECOMMENDED`, `RECIPIENT_COMPLEMENT_OMITTED`, `CONSTRUCTION_RECOMMENDED`, `EVENT_RECOMMENDED` and `FOREIGN_TRADE_RECOMMENDED`. The invoice detail returns the stored `nfse` and `substituted_by_invoice_id`.

The company's own defaults are `FiscalFields.ApproximateTaxSimplesPercent`, `ApproximateTaxFederalPercent`, `ApproximateTaxStatePercent`, `ApproximateTaxMunicipalPercent`, `IssRate`, `MunicipalRegistration` and `SpecialTaxRegime` (see Fixing the issuer); a group sent in `Nfse` overrides them for that document.

### Activity warnings on issue

`Issue` returns the same result map as before with a `warnings` key added: always present, a `[]any` of `map[string]any` with `code`, `message` and `field` (`nil` when the finding has no field), empty when there is none. The codes are `MEI_ACTIVITY_NOT_ALLOWED`, `ACTIVITY_NOT_REGISTERED` and `MEI_NO_ICMS_ACTIVITY`. The document is issued either way, unless the owner turned on `BlockActivityMismatch` (see Fixing the issuer).

```go
result, err := inv.Issue(req)
for _, w := range result["warnings"].([]any) {
	fmt.Println(w.(map[string]any)["code"])
}
```

`IssueRequest.AcceptLanguage` (`pt-BR`, `en` or `es`; the API falls back to English) localizes the warning messages of `Issue` and `Validate`. It is sent as the `Accept-Language` header only, never in the body, and omitted when empty.

### Checked before the request goes out

`Issue()` refuses, with an `*InvoiceError` and no network call, anything the authorizer is certain to reject:

- `NCM`, when set, must be the full 8 digits, or `00` for a service line. Any other 2-digit chapter is not accepted: the SEFAZ rejects it with `777`.
- `Barcode` (cEAN), when set, must be `SEM GTIN` or a GTIN of 8, 12, 13 or 14 digits, and a GTIN's GS1 check digit must be right (a mistyped digit is caught here instead of by the SEFAZ).
- `RecopiNumber` (nRECOPI), when set, must be the 20-digit RECOPI number; the SDK checks its two modulo-11 check digits (MOC §8.5) before sending.
- On NFE, an item's `Description` (xProd) is at most 120 characters. NFSE descriptions are not bound by it.
- `Discount`, when set, is zero or more; `IssuedAt`, when set, is not the zero `time.Time`; `Purpose` and `Direction`, when set, are one of their constants.
- An item's `Fuel` needs `AnpCode`, `AnpDescription` and `ConsumerState`, and is refused beside `ExtraGroups["comb"]`.
- On NFE, a `RecipientAddress` with `State` `EX` (a buyer abroad) needs `CountryCode` instead of `ZipCode`.
- `RecipientAddress.Street` and `Neighborhood`, when set, need at least 2 characters after trimming, on either document type.
- On NFE, every free-text field sent — `ClientName`, each item's `Description`, `Unit`, `PurchaseOrder`, `PurchaseOrderItem` and `Observations`, the `Fuel` group's text fields, every `RecipientAddress` field, `ForeignID` and every `Export` field — is checked for characters the NF-e cannot carry. Anything the NF-e cannot carry (emoji, CJK, Cyrillic…) is refused, and the error names the field and the character. Accented Portuguese and anything else in ISO-8859-1 (latin1) is fine; tabs and line breaks are collapsed into a space, and typographic quotes, dashes, ellipsis, bullet, `€` and `™` are converted by the API (`‘ ’ ‚` to `'`, `“ ” „` to `"`, `– — −` and `•` to `-`, `…` to `...`, `€` to `EUR`, `™` to `TM`). The SDK sends them unchanged. NFSE is not checked.
- On NFSE, every `Nfse` group, the new `IbsCbs` groups and the new line and recipient fields are checked for the shapes the API fixes (patterns, lengths, enumerations, ranges and decimal places, and the groups that take exactly one of several members); the error names the path. What depends on the company, the service code or the environment is the API's and comes back by name.
- On NFSE, an item with `TaxRetained: ptr(true)` needs a `RecipientAddress` with `Street`, `Number`, `Neighborhood`, `City`, `State` and `ZipCode` (`CityCode` optional): the ISSQN is retained by the tomador, and the city authorizer refuses the document without their address (`E0237`).

## Retrying safely

Issuing is the one call you must not repeat blindly. If the response is lost — a
timeout, a dropped connection — the document may well have been authorized, and a
second attempt issues a **second** fiscal document: another credit, another number
burned, and undoing it means cancelling, which has a deadline.

Pass an idempotency key to make the retry safe:

```go
key := uuid.NewString()

result, err := inv.Issue(stackin.IssueRequest{
	DocumentType:   stackin.NFSE,
	ClientName:     "Maria Silva",
	TaxID:          "12345678909",
	Items:          []br.Product{{Description: "Consultoria", UnitPrice: ptr(1500.00)}},
	IdempotencyKey: key,
})
```

`Reissue` takes it as a call option instead, since it has no request struct:

```go
result, err := inv.Reissue("<invoice-id>", stackin.WithIdempotencyKey(key))
```

Retry with the **same key and the same body** and you get the first response back,
replayed — no second document, no credit consumed. Reissue takes the same argument.

| Situation | What the API does |
|---|---|
| New key | issues normally, records the response |
| Same key, same body | replays the recorded response |
| Same key, different body | API error 422 |
| Same key, first call still running | API error 409 |
| Previous attempt failed | key is released — the retry issues |
| Key older than 24 hours | treated as new |

Generate the key yourself and keep it for as long as you might retry — one UUID per
business event, not per HTTP call. The SDK never generates one, because a key minted
per call would protect nothing, and because two genuinely separate invoices for the
same customer and amount on the same day are a normal thing to issue.

## Correcting a document

Some mistakes don't need a cancellation. A wrong product name, wrong
transport details, a typo in the extra information — a **CC-e** (carta de
correção) fixes those, and it is free: no new credit, no burned series
number, no reissue.

```go
result, err := inv.Correct(
	"35240912345678000199550010000000011000000017",
	stackin.NFE,
	"Transportadora corrigida para Rapido Ltda",
)
```

The correction text is 15 to 1000 characters, and the access key must be an NF-e access key (44 characters) — both checked locally before the call. Any other key, an NFS-e's 50-character one included, returns an `*InvoiceError`: NFS-e has no correction letter, so cancel and reissue instead.

What a CC-e **cannot** fix: anything that changes the tax owed (base, rate,
price, quantity, totals), the buyer or the seller, or the issue date. Those
still mean cancelling and reissuing. The API sends the legally fixed wording
that says exactly this, attached to every correction.

The original document does not change — the CC-e is an event attached to it, and
the authorized XML stays as it was. A document accepts at most 20 of them, and
they are numbered for you.

**NF-e only.** NFS-e has no correction letter. The key already says which one it is, so a key that is not an NF-e access key is refused locally with an `*InvoiceError`. What only the API can know stays an `*APIError` with status `409`: an NF-e-shaped key sent with `stackin.NFSE`, or a key for a document the API does not hold. The NF-e key is 44 characters: digits, except positions 7 to 18, which may carry the uppercase letters of an alphanumeric CNPJ.

## Invalidating unused numbers

NF-e numbering is sequential and the SEFAZ expects it to have no gaps. A number
gets reserved the moment issuing starts, so a submission that fails afterwards —
a rejection, a timeout — leaves a hole in the series. Reporting that range is how
you close it.

```go
result, err := inv.Invalidate(stackin.InvalidationRequest{
	Series:      "1",
	NumberStart: 10,
	NumberEnd:   12,
	Reason:      "Numeracao reservada e nao utilizada por falha no ERP",
})
```

The reason is 15 to 255 characters and the range is inclusive; both are checked
locally, as is `number_end` not being below `number_start`.

A number that already reached the authorizer can't be invalidated. The API checks
its own records first and answers `409` naming the offending numbers, without a
round trip — and the authorizer checks again for what we can't see from here.

**NF-e only**, and it takes no access key: there is no document to point at.

Ranges already reported are listed, a page at a time, with the SEFAZ `status` and
`protocol` of each — read it before reporting the same range twice:

```go
page, err := inv.Invalidations(stackin.PageQuery{Limit: 20})
```

## Before the first document, and after a refusal

```go
ready, err := inv.Readiness()          // GET /company
if ready["ready"] == false {
	fmt.Println(ready["missing"])       // certificate, certificate_expired, certificate_unreadable, address, state_registration, plan
	fmt.Println(ready["by_document_type"], ready["fix_url"])
}

why, err := inv.Rejection(invoiceID)   // a rejected document, by its local id
fmt.Println(why["code"], why["explanation"], why["steps"], why["suggested"])

stats, err := inv.Stats(7)             // totals, by type and status, this week against the last
```

`Readiness()` says whether the company can issue right now and, when it cannot,
what is missing, plus the certificate's expiry, the tax regime (CRT) and the
default série per document type. `by_document_type` says it per `nfe`/`nfse`,
with the address fields at fault; `fix_url` is the dashboard screen for the first
blocker; `suggested_fiscal_fields` is what the CNPJ registry suggests, never
applied. `Rejection()` reads the authorizer's answer
(`Submissions()` has it raw) in plain words, with the field to fix and, when there
is one, a suggested value; a document that is not rejected is an `*APIError` 409.
`Stats()` takes `days` from 1 to 365, checked locally; `0` sends nothing and the
API answers for 30.

## Fixing the issuer

`Company.Update()` (`PATCH /company`) fixes what `Readiness()` reports missing and
answers the same fields, plus the stored `address` and `fiscal_fields`:

```go
company := stackin.NewCompany(stackin.WithAPIKey(os.Getenv("STACKIN_API_KEY")))

result, err := company.Update(stackin.CompanyUpdate{
	Address: &stackin.CompanyAddress{
		Street:           "Av. Paulista",
		Number:           "1000",
		Neighborhood:     "Bela Vista",
		MunicipalityCode: "3550308", // 7-digit IBGE code, in the company's state
		ZipCode:          "01310-100",
	},
	FiscalFields: &stackin.FiscalFields{TaxRegime: "1", SimplesNacional: "3"}, // owner only
})
fmt.Println(result["ready"], result["missing"])
```

Only what is set is sent. There is no complement, and the state changes only in
the dashboard. `MunicipalityName` is derived from the code when left out. The
municipality code (7 digits), the CEP (8 digits, mask stripped) and the
`TaxRegime` (1–4), `SimplesNacional` and `SimplesApuracao` (1–3) and
`SimplesApuracaoIbsCbs` (1 or 3) codes are checked locally. The `FiscalFields` percentages (two decimals, a comma accepted), `MunicipalRegistration` and `SpecialTaxRegime` are checked locally too, and pointing one at `""` clears it. `FiscalFields` are the company owner's alone: anyone else gets an
`*APIError` 403. An OAuth credential needs `company:write`
(`*InsufficientPermissionError` without it). A 503 means the IBGE table could not
be read: nothing was written, retry after `Retry-After`.

`CompanyUpdate.BlockActivityMismatch` (`*bool`, owner only, anyone else gets an `*APIError` 403) makes the API refuse an issuance with `MEI_ACTIVITY_NOT_ALLOWED` or `ACTIVITY_NOT_REGISTERED` as a 422 instead of a warning. It is sent only when set, so `ptr(false)` turns it off:

```go
block := true
company.Update(stackin.CompanyUpdate{BlockActivityMismatch: &block})
```

Two more settings are the owner's alone:

```go
sync := false
address := "0"
company.Update(stackin.CompanyUpdate{
	// Stop reading received NF-e
	ReceivedSyncEnabled: &sync,
	// Leave the address of a recipient identified by CPF out of the NFS-e
	FiscalFields: &stackin.FiscalFields{NFSeRecipientCPFAddress: &address},
})
```

`ReceivedSyncEnabled` false stops every read of received NF-e: nothing new is stored or billed, and the notes already received stay listed. True resumes from where it stopped. `NFSeRecipientCPFAddress` is `"1"` to send the address of a recipient identified by CPF (the default), `"0"` to leave it out and `""` to clear the setting; it is still sent when the recipient withholds the ISS or the IBS/CBS group places the supply at the recipient's address. `Readiness()` answers both as stored: `received_sync_enabled` and `fiscal_fields`.

## Suggesting a classification

```go
suggestion, err := inv.Classify(stackin.ClassifyRequest{
	Description:    "Cerveja artesanal IPA 500ml",
	DocumentType:   stackin.NFE,
	RecipientState: "SP",
	Answers:        map[string]any{"purpose": "resale"}, // optional, from missing_information
})
best := suggestion["primary_candidate"] // ncm, cfop, cst/csosn, cest, confidence
```

**A suggestion, never a decision.** Every code in a candidate is read from the
published tables, but the NCM and CFOP decide the tax owed: show it, have someone
confirm it, and only then put it on an item. `missing_information` lists what
would settle it; answer through `Answers` and ask again. `Description` is 3 to
500 characters, checked locally.

`Answers` takes `origin` — `"resale"` or `"own_production"` — to settle an NF-e's CFOP: a
resold product is `x102`, the company's own production `x101`. When the description does
not say which, `missing_information` asks for it. `ClassifyRequest.AcceptLanguage`
(`pt-BR`, `en` or `es`) is sent as the `Accept-Language` header only.

## Documents issued against you

Everything above serves the **issuer**. These two serve the **recipient**: what
suppliers billed to this CNPJ, and the formal answer to it.

Reading the list never calls the SEFAZ. Collecting runs on a schedule on the API
side, every six hours, and `SyncReceived()` asks for it now. After a read that
finds nothing more the SEFAZ makes the CNPJ wait an hour; a sync inside that wait
comes back as a `*stackin.RateLimitedError` with `Code` `DISTRIBUTION_COOLDOWN`,
`RetryAt` and `RetryAfter` (seconds).

The first 50 received documents a month are included in every plan; each one
after that takes R$ 0,05 from the account credit. Some existing accounts are
exempt, and `Usage().ReceivedFree` says whether this one is.

Besides `data`, the page carries a `sync` object that says how fresh the list is:

| Field | Meaning |
|---|---|
| `status` | `ok` (the last read worked), `cooling_down` (the SEFAZ asked for a wait), `failing` (reads keep failing) or `never` (nothing read yet: no certificate, or the first sweep is pending) |
| `next_sync_at` | no read is allowed before this instant (UTC) |
| `competing_reader` | `true` when the SEFAZ blocks the reads because another system reads the same CNPJ with the same certificate |
| `hint` | the usual cause and what to do, in the language of `WithAcceptLanguage` (`pt-BR`, `en` or `es`) |

`Received()` takes `WithAcceptLanguage` for the `hint`; `last_synced_at`, `failing_since`, `error_code`, `error_message` and `gaps_pending` come in the same object.

```go
sync, err := client.SyncReceived()
var limited *stackin.RateLimitedError
if errors.As(err, &limited) {
    fmt.Println("next read allowed at", limited.RetryAt)
} else if err != nil {
    log.Fatal(err)
} else {
    fmt.Println(sync.Stored, "new documents")
}

page, err := client.Received(20, 0, stackin.WithAcceptLanguage("en"))
if err != nil {
    log.Fatal(err)
}
fmt.Println(page["total"], page["sync"])

if _, err := client.Manifest(accessKey, stackin.Ciencia, ""); err != nil {
    log.Fatal(err)
}
_, err = client.Manifest(
    accessKey,
    stackin.OperacaoNaoRealizada,
    "Mercadoria nunca chegou ao endereco",
)
```

Before you answer a document the SEFAZ sends only a **summary** (`resNFe`): access
key, issuer, amount, date. The **full document** (`nfeProc`) arrives after a
manifestation, and the `schema` field on each row says which one you hold.

The four answers are `210200` Confirmação da Operação, `210210` Ciência da
Operação, `210220` Desconhecimento da Operação and `210240` Operação não
Realizada. Only the last one takes a reason, and it requires one — both rules are
checked locally, before the request goes out, because a round trip to be told a
fixed rule is a round trip wasted.

## What was issued, and the plan behind it

`History` lists what this company issued, newest first. `ExternalReference` finds
the documents issued with exactly that reference, and `Fields: "summary"` returns a
lighter item per invoice.

```go
page, err := client.History(stackin.HistoryQuery{
	ExternalReference: "order-1234",
	Fields:            "summary",
	Limit:             20,
})

usage, err := client.Usage() // GET /api/v1/company/usage
fmt.Println(usage.PlanName, usage.UsedInvoices, "/", usage.IncludedInvoices)
fmt.Println(usage.UsedReceived, "/", usage.IncludedReceived, "received, free:", usage.ReceivedFree)
fmt.Println("credit (cents):", usage.CreditBalance)
```

`Usage()` returns a `*stackin.Usage`: `PlanName`, `PlanSlug`, `IncludedInvoices`,
`UsedInvoices`, `OveragePriceCents` (nil when the plan has no overage),
`IncludedReceived`, `UsedReceived`, `ReceivedPriceCents`, `ReceivedFree`,
`CurrentPeriodStart`, `CurrentPeriodEnd` (nil when open-ended), `CreditBalance`
(cents) and `CompaniesOnAccount`. The numbers are the paying account's, shared by
every company it holds.

## Saved clients

The company keeps the recipients it issues to. A successful issuance saves a new recipient on its own; `Clients` reads and edits them, and `IssueRequest.ClientID` issues to one without retyping it.

```go
clients := stackin.NewClients(stackin.WithAPIKey("..."))

page, err := clients.List(stackin.ClientQuery{Search: "acme", Limit: 20}) // active ones, by name
inactive := false
clients.List(stackin.ClientQuery{IsActive: &inactive})                  // the deactivated ones

acme, err := clients.Create(stackin.ClientFields{Name: "ACME Ltda", TaxID: "11.222.333/0001-81"})
var exists *stackin.ClientAlreadyExistsError
if errors.As(err, &exists) {
	acme, err = clients.Get(exists.ClientID) // it was there already
}
id := acme["id"].(string)

phone, empty := "+5511999999999", ""
clients.Update(id, stackin.ClientChanges{Phone: &phone, Notes: &empty}) // "" clears
clients.Deactivate(id)                                                  // kept, hidden from List
clients.Reactivate(id)
clients.Erase(id)                                                       // gone for good (erasure request)

stackin.NewInvoice(stackin.WithAPIKey("...")).Issue(stackin.IssueRequest{
	DocumentType: stackin.NFSE,
	ClientID:     id, // name, tax id, address from it
	Items:        items,
})
```

- `List` filters by `Search` (part of the name, the tax id masked or not, or the foreign id), `Source` (`manual`, `issued`, `issuance`) and `IsActive` (nil lists the active clients, as the API does), and pages with `Limit`/`Offset`. `SortBy` takes `name`, `last_used_at`, `created_at` or `uses_count`.
- `Update` sends only the fields set in `ClientChanges`: a nil pointer is left alone, one pointing at `""` clears the field, `Address` replaces the whole address and `ClearAddress` removes it. The API checks the client as a whole, so clearing a Brazilian client's tax id is refused like a create without one.
- On `Issue`, the client fills whichever of `ClientName`, `TaxID`, `ForeignID` and `RecipientAddress` are empty; the ones set win, and the empty ones are left out of the request. The client's e-mail and phone likewise fill `ClientEmail` and `ClientPhone` when empty. With `ClientID` the address checks apply only to a `RecipientAddress` that is set: the API checks the merged request. A deactivated client is refused there with a `*stackin.ClientInactiveError` (422) until it is reactivated.
- `UpdateClient: true` rewrites an existing client with that request's recipient data. Left false, the issuance only counts one more use of it.
- `ClientEmail` and `ClientPhone` (8 to 15 digits, optional leading `+`) are saved on the client created after a successful issuance, or on an existing one only with `UpdateClient: true`, and only the ones sent. They are also kept on the invoice and sent again on a reissue (which does not touch the client), and written into the fiscal document: NF-e `dest/email` (up to 60 characters) and `dest/enderDest/fone` (digits only, up to 14, only with a `RecipientAddress`); NFS-e `toma/email` (up to 80) and `toma/fone` (up to 20 digits). The phone goes out digits only, area code first; a `+55` is dropped unless the recipient is abroad. A value the layout cannot carry (too long, an e-mail with characters beyond Latin-1) is left out of the document and the issuance goes on.
- `Erase` is `DELETE /clients/{id}?permanent=true` (204, no body): it deletes the client for good, active or not, and it cannot be undone. Its name, tax id, contacts, address and notes go; documents already issued keep their own copy of the recipient. `Deactivate` sends no flag and keeps the client.
- Reading needs `invoice:read`; creating, editing, deactivating and erasing need `invoice:issue`. `WithCompany` and `ForCompany` work here as on `Invoice`.

### Reading the XML of a received document

```go
xml, err := client.ReceivedXML(accessKey)
if err != nil {
    log.Fatal(err)
}
os.WriteFile(accessKey+".xml", xml, 0o644)
```

`ReceivedXML` returns the procNFe as raw bytes. A document held only as a summary answers 409 with `Code` `RECEIVED_XML_NOT_AVAILABLE` until it is manifested; 402 is a `*PaymentRequiredError` with `Code` `RECEIVED_PAYMENT_REQUIRED`. Downloading is never billed.

## Webhooks

`Webhooks` registers where the company's events are delivered: `invoice.authorized`,
`invoice.rejected`, `invoice.cancelled`, `invoice.corrected`, `received_invoice.stored` and
`received_invoice.full_document` (`stackin.WebhookEvents`).
An endpoint receives the events of the credential's own environment only.

```go
hooks := stackin.NewWebhooks(stackin.WithAPIKey("..."))

endpoint, err := hooks.Create(stackin.WebhookEndpoint{
	URL:    "https://shop.example/stackin",
	Secret: os.Getenv("STACKIN_WEBHOOK_SECRET"),                 // 16 to 255 characters
	Events: []string{"invoice.authorized", "invoice.rejected"}, // nil: every event
})
hooks.List()                                   // a plain list; secrets are never returned
hooks.Deliveries(stackin.PageQuery{Limit: 20}) // every attempt: status, attempts, last_error
hooks.UpdateEvents(endpoint["id"].(string), []string{"invoice.cancelled"}) // replaces the events, keeps queued deliveries
hooks.Delete(endpoint["id"].(string))          // stops delivery, keeps the history
```

The secret signs every delivery and is not returned again, so keep it. An `https://`
URL, the secret's length and the event names are checked locally; the API also
refuses a URL that points at a private network. On an OAuth credential every call
needs `webhook:manage`. `WithCompany` and `ForCompany` work here as on `Invoice`.

## Items catalog

The company keeps the products and services it sells in one catalog, told apart by `Kind` (`product` for an NF-e, `service` for an NFS-e). `Items` reads and edits it, and `br.Product.ItemID` issues a line from one without retyping it.

```go
items := stackin.NewItems(stackin.WithAPIKey("..."))

page, err := items.List(stackin.ItemQuery{Kind: "product", Search: "cafe", Limit: 20}) // active ones, by description

// Upsert by ExternalReference (or Code): created is true for a 201, false for a 200.
// UnitPrice and ISSRetained are pointers: nil is not sent, &zero / &no are.
price := 18.9
coffee, created, err := items.Upsert(stackin.ItemFields{
	Kind: "product", Description: "Cafe torrado 500g", Code: "CAF-500",
	UnitPrice: &price, Unit: "UN", ExternalReference: "ns-variant-1", Source: "nuvemshop",
	NCM: "09012100", CFOP: "5102",
})
var exists *stackin.ItemAlreadyExistsError
if errors.As(err, &exists) {
	coffee, err = items.Get(exists.ItemID) // the code belongs to another item
}
id := coffee["id"].(string)

notes, empty := "fresh", ""
items.Update(id, stackin.ItemChanges{Notes: &notes, Unit: &empty}) // "" clears
items.Deactivate(id)                                               // kept, hidden from List
items.Reactivate(id)

stackin.NewInvoice(stackin.WithAPIKey("...")).Issue(stackin.IssueRequest{
	DocumentType: stackin.NFE,
	ClientID:     clientID,
	Items:        []br.Product{{ItemID: id, Quantity: 2}}, // description, price, unit and fiscal codes from it
})
```

- `List` filters by `Kind`, `Search` (part of the description, code or external reference; digits also match the NCM and GTIN), `Source` (`manual`, `import`, `nuvemshop`, `invoice`) and `IsActive` (nil lists the active items, as the API does), and pages with `Limit`/`Offset`. `SortBy` takes `description`, `code`, `unit_price`, `last_used_at`, `created_at` or `uses_count`.
- `Upsert` is the public `POST /items` (`ItemFields.UnitPrice *float64` and `ISSRetained *bool` are pointers, so a price of `0` and `iss_retained: false` can be sent while nil is left out; the price goes out as a decimal string, and `UnitPriceText: "18.9000000001"` (up to 10 places, checked) keeps every digit a float would round. `ItemChanges` has the same `UnitPriceText *string`, `""` clearing the price): it updates the company's item with the same `ExternalReference` (or the same `Code` when none is sent) with the fields sent, and keeps its source and active flag; otherwise it creates one. Sending the same fields twice never makes two items. `Source` is used only when it creates. `Create` is the same call without the `created` flag (kept for parity with `Clients`).
- `Update` sends only the fields set in `ItemChanges`: a nil pointer is left alone and a text pointing at `""` clears the field. `ISSRetained *bool` tells `false` from unset. The API checks the item as a whole, so turning a product into a service while it still has an `NCM` is refused (422).
- `Deactivate` is `DELETE /items/{id}` (204, no body). A deactivated item still holds its code and is refused on `Issue` until `Reactivate`.
- On `Issue`, a line with `ItemID` may leave `Description` empty: it is left out of the request and the catalog fills it, with `Unit`, `Barcode`, `NCM`, `CFOP`, `CEST`, `Tax`, `ServiceCode`, `TaxRetained` and the price (when neither `Amount` nor `UnitPrice` is set). A field set on the line wins. With `ItemID`, the SDK does not default `Unit` to `UN`, sends `tax_retained` only when `TaxRetained` is set (it is a `*bool`, so `ptr(false)` turns off a retention the item has) and does not require `NCM`/`CFOP` locally on an NF-e: the API checks the filled line. An item whose tax situation needs an ICMS base and rate is refused (`*ItemTaxRequiredError`) unless the line sends its own `Tax`.
- Reading needs `invoice:read`; creating, editing and deactivating need `invoice:issue`. `WithCompany` and `ForCompany` work here as on `Invoice`. Responses are plain maps, as on `Clients`.

### Item images

A product or a service holds up to 10 images, one of them the primary. Reading the gallery needs `product:read` or `service:read` (by the item's kind); sending, ordering, choosing the primary and removing need `product:write` or `service:write`.

```go
gallery, err := items.Images(id) // Enabled, MaxImages, limits and Data, the images in order

file, _ := os.Open("front.jpg")
defer file.Close()
image, created, err := items.AddImage(id, stackin.ImageFile{Name: "front.jpg", Content: file}, true)

image, created, err = items.AddImageURL(id, stackin.ImageURL{
	URL: "https://cdn.example.com/back.jpg", Source: "nuvemshop", ExternalReference: "img-7",
})

items.OrderImages(id, []string{secondID, firstID}) // every image once
items.SetPrimaryImage(id, secondID)
items.DeleteImage(id, firstID) // removing the primary promotes the next one
```

- `created` is true for the API's 201 and false for its 200, the image the item already had (same bytes, or same `Source` and `ExternalReference`).
- JPEG, PNG or WebP up to 4 MB as a file (5 MB from a URL); JPEG and PNG up to 4096 x 4096 and WebP up to 2048 x 2048. The SDK checks none of it: the API judges the bytes and answers 422 with the code in `APIError.Code`.
- A URL must be `https` on port 443, on the public internet. `Source` is `manual` when empty, or `nuvemshop`, `yampi`, `wix`, `shopify`, `woocommerce`.
- Every image `url` is signed and valid for one hour: read the item again for a new one instead of storing it. An item read carries `images` and `primary_image_url`.
- Sending is limited to 120 requests per minute per company (`*RateLimitedError`). While sending is off the gallery answers `Enabled` false, and sending and removing answer `*ItemImagesUnavailableError`. The other refusals are `*ItemImageNotFoundError` and `*ItemImageLimitReachedError`.

## XML of an issued document

`XML` returns the authorized XML of a document this company issued, as text: an NF-e's `nfeProc` (the signed NF-e with the SEFAZ's `protNFe`) when that answer was kept, else the signed NF-e; an NFS-e as the national ADN returned it. It reads what the API stored and does not call the authorizer.

```go
xml, err := client.XML(accessKey, stackin.NFE)
if err != nil {
    log.Fatal(err)
}
os.WriteFile(accessKey+".xml", []byte(xml), 0o644)
```

A key this company has no document for is an `*APIError` 404. Like `Pdf`, it takes the `DocumentType`, which the route requires.

## Received documents in detail

`ReceivedInvoices` reads what suppliers issued against the company: the counts, one document in full and its DANFE. Listing, the XML, the manifestation and the sync stay on `Invoice`.

```go
received := stackin.NewReceivedInvoices(stackin.WithAPIKey("..."))

stats, err := received.Stats(30)       // 1 to 365 days; 0 lets the API answer for 30
detail, err := received.Detail(id)     // the id the listing returns: summary, full NF-e, events
danfe, err := received.Pdf(id)         // raw bytes
os.WriteFile("danfe.pdf", danfe, 0o644)
```

`Pdf` is an `*APIError` 404 until the full document arrived, and a `*PaymentRequiredError` on 402. `WithCompany` and `ForCompany` work here as on `Invoice`.

## Numbering, NFS-e profile and connected apps

Three reads on `Company`:

```go
company := stackin.NewCompany(stackin.WithAPIKey("..."))

counters, err := company.DocumentCounters() // the next number per document type and series
apps, err := company.ConnectedApps()        // apps authorized on the company, scopes and expiry
profile, err := company.NFSeProfile(stackin.NFSeProfileQuery{
	ServiceCode:    "1.07",                   // defaults to the company's own
	CompetenceDate: time.Now(),               // defaults to today in the company's city
})
```

`NFSeProfile` says which NFS-e request fields and company settings the company may fill in the credential's environment. `ConnectedApps` needs `invoice:read` on an OAuth credential.

When the numbers were already used elsewhere, the owner sets the next one:

```go
counter, err := company.SetDocumentCounter(stackin.DocumentCounterUpdate{
	DocumentType: stackin.NFE,
	Series:       "1",
	NextNumber:   1501,
}) // PUT /company/document-counters
```

`NextNumber` (1 to 999999999) replaces the current one, higher or lower, and is not checked against the authority. `Series` (1 to 3 characters) defaults to `"1"`. The counter is shared by homologation and production. Anyone but the company owner gets an `*APIError` 403, and an OAuth credential needs `company:write`.

## Countries, fiscal fields and postal codes

`FiscalReference` also reads the data a company form is built from:

```go
reference := stackin.NewFiscalReference(stackin.WithAPIKey("..."))

countries, err := reference.Countries()
states, err := reference.Subdivisions("BR")
fields, err := reference.FiscalFields("BR")      // what Company.Update takes, with labels and options
itemFields, err := reference.ItemFields(stackin.NFSE)
address, err := reference.PostalCode("01310100") // street, neighbourhood, IBGE city code, state
```

A CEP without 8 digits is an `*APIError` 422 and an unknown one a 404, in which case the address is typed by hand.

## Integrations

`Integrations` reads the platform accounts connected to the company, read only, in the credential's own environment. An OAuth credential needs `integration:read`.

```go
integrations := stackin.NewIntegrations(stackin.WithAPIKey("..."))

all, err := integrations.List()
one, err := integrations.Get(id)
orders, err := integrations.Orders(id, stackin.OrderQuery{Status: "authorized", Page: 1, PerPage: 50}) // most recently updated first
requests, err := integrations.DataRequests(id) // personal-data requests, newest first
```

An id the company does not have is an `*APIError` 404. `WithCompany` and `ForCompany` work here as on `Invoice`.

## The user behind an OAuth token

`Me` reads the person who approved an OAuth token: their profile, the account they bill on and their notifications. An API key belongs to a company, not a person, so every call here answers an `*APIError` 403 whose `Detail` carries `user_required`.

```go
me := stackin.NewMe(stackin.WithAPIKey("<OAuth access token>"))

profile, err := me.Profile()           // id, e-mail, name, language
account, err := me.Account()           // account, balance and the covered companies
usage, err := me.Usage()
details, err := me.UsageDetails()      // by company and day
plans, err := me.Plans()
packs, err := me.CreditPacks()
ledger, err := me.CreditTransactions(stackin.CreditQuery{Type: "purchase", PageQuery: stackin.PageQuery{Limit: 20}})

inbox, err := me.Notifications(stackin.NotificationQuery{Limit: 20}) // unread first
err = me.MarkNotificationRead(id)
err = me.MarkAllNotificationsRead()
```

The scopes are `account:read` (`Profile`, `Account`), `billing:read` (usage, plans, ledger, credit packs) and `notifications`. Only the companies the token was granted are counted and listed.

## Several companies on one credential

An API key is one company and needs nothing here: with no company set, requests are exactly what they were before. A credential authorized for several companies (an OAuth connection) has to say which one each call acts on, by the company id or its CNPJ (punctuation is ignored). It goes out as the `X-Stackin-Company` header on every request, lookups included.

```go
client := stackin.NewInvoice(
	stackin.WithAPIKey(token),
	stackin.WithCompany("00.000.000/0001-91"),
)

// One call on another company; client itself is unchanged.
client.ForCompany("6f1c2b8e-...").Consult("ACCESS_KEY...", stackin.NFE)

// Which companies this credential reaches, and what it may do on each.
access, err := client.Companies() // GET /api/v1/me/companies
for _, company := range access.Companies {
	fmt.Println(company.CompanyID, company.Name, company.TaxID, company.Permissions)
}
```

`Companies()` returns an `*AuthorizedCompanies` (`Environment`, `Companies []AuthorizedCompany`). An API key lists as its one company with every permission.

Three answers come back typed, and none of them is worth repeating unchanged:

| Error | When |
|---|---|
| `*stackin.CompanyRequiredError` | 422 `company_required`: the credential covers several companies and the call named none. `Companies` lists them. |
| `*stackin.CompanyNotInScopeError` | 403 `company_not_in_scope`: the company named is not covered. `Companies` lists the ones that are. |
| `*stackin.InsufficientPermissionError` | 403 `INSUFFICIENT_PERMISSION`: the company is covered but the permission is missing. `Description` reads `needs X, has Y, company=<id>`. |

Each wraps the `*APIError` it used to be, so `errors.As(err, &apiErr)` keeps working; a plain type assertion to `*APIError` does not match them.

## OAuth2 and token renewal

An OAuth connection hands out an access token that lasts an hour and a refresh token that rotates. `OAuth` keeps both for you: pass it to `WithOAuth` in place of `WithAPIKey` and each request carries the current access token.

```go
oauth := stackin.NewOAuth("CLIENT_ID", refreshToken,
	stackin.WithOAuthAccessToken(accessToken),                   // optional
	stackin.WithOAuthExpiresAt(expiresAt),                       // optional
	stackin.WithOAuthOnRefresh(func(pair stackin.TokenPair) {
		save(pair.AccessToken, pair.RefreshToken, pair.ExpiresAt) // persist the new pair
	}),
)

client := stackin.NewInvoice(stackin.WithOAuth(oauth))
```

- The token is renewed through `POST /oauth/token` (`grant_type=refresh_token`, no client secret) when it is missing or expires within 60 seconds. `AccessToken()` returns the current one and `Refresh()` renews it now.
- A 401 renews the token once and repeats the request once; a second 401 is the usual `*APIError`. A fixed API key is never renewed or repeated.
- Every refresh rotates the refresh token and the old one stops working, so `WithOAuthOnRefresh` must store the pair it receives; presenting a spent refresh token again revokes the whole chain, except a retry of the same call within 30 seconds.
- A failed renewal (`invalid_grant`, for one) is an `*APIError` carrying the API's message.
- Refreshes are serialized by an in-process lock. When several processes share one refresh token, pass a lock that spans them with `WithOAuthLock` (any type with `Acquire()` and `Release()`).
- `WithOAuthBaseURL` points the refresh at another authorization host; by default it is the client's own host.
- Printing an `OAuth` or a `TokenPair` never shows a token, and no error message carries one.

## Looking up a code, or who a CNPJ belongs to

Two more clients, for the tables an issuer reads while filling a document. Neither writes anything.

```go
ref := stackin.NewFiscalReference(stackin.WithAPIKey("..."))   // country BR by default

ref.NCM.Get("84716052")                                        // one code
ref.NCM.Search(stackin.SearchQuery{Term: "teclado", Limit: 5}) // a page of matches
ref.CFOP.Get("5102")
ref.Kinds()                                                    // what this country has
ref.Kind("ibs_cbs_class").Get("000001")                        // any kind, named or not
ref.Search(stackin.SearchQuery{Term: "teclado"})               // every kind at once

stackin.NewTaxpayer(stackin.WithAPIKey("...")).Get("00000000000191")
```

`CFOP`, `NCM`, `CEST`, `CST`, `CSOSN`, `IssService`, `IcmsFuel` and `IbsCbsClass` have accessors. **`Kind(name)` reaches anything else**, including a classification published after this release — ask `Kinds()` rather than trusting this list.

`Cities(name, CityQuery{State, Country})` lists the municipalities whose name starts with `name`, at most 20, each with its IBGE `code` — issuing resolves `CityCode` by itself, so this is for a name that matches more than one:

```go
ref.Cities("santa rita", stackin.CityQuery{State: "SP"}) // [{country: BR, code: ..., name: ..., state: SP}]
```

`CalculateIbsCbs(IbsCbsCalculationRequest)` simulates the IBS and CBS of 1 to 990 items (`POST /ibs-cbs/calculate`, scope `invoice:read`). It needs no company, issues nothing and stores nothing:

```go
amount, city := 100.0, 0.0
calc, err := ref.CalculateIbsCbs(stackin.IbsCbsCalculationRequest{
	DocumentType:  "nfe", // nfe (default), nfce or nfse: only picks the model the cClassTrib is checked for
	OperationDate: "2026-03-10",
	Items: []stackin.IbsCbsCalculationItem{
		{CST: "000", Classification: "000001", Amount: &amount}, // Amount or Base is required
	},
	Rates: &stackin.IbsCbsRates{RateCity: &city}, // optional; an item's own rate wins
})
fmt.Println(calc.Total.Ibs, calc.Total.Cbs, calc.Items[0].RatesSource)
```

Only what is set is sent. Left out, the official 2026 rates apply to a 2026 date (CBS 0.9%, IBS UF 0.1%, IBS Mun 0%); for any other year the API refuses the call with `IBS_CBS_RATES_REQUIRED` (an `*APIError` 422). The item count, the `CST` (3 digits) and `Classification` (6 digits) patterns, `Amount`/`Base` greater than zero, rates and reductions between 0 and 100 and the `OperationDate` format are checked locally. The result is typed (`IbsCbsCalculation`, `IbsCbsCalculatedItem`, `IbsCbsIndicators`, `IbsCbsAppliedRates`, `IbsCbsAmounts`) and keeps every amount and rate as the decimal string the API sends. The amounts are the NF-e's: the simulation does not compute an NFS-e's, which the Sefin Nacional does.

`metadata` comes back as the API sends it and differs per kind: `utrib` on an NCM, `ncm_code` on a CEST, `tax_type` on a CST, `nil` on an ISS service.

Three things worth knowing before you loop:

- **These share the invoice read allowance** — 600 calls a minute per key, the same bucket `Consult`, `History`, `Received` and `Pdf` draw from. One `Search` page beats N `Get` calls.
- **Ordering is fixed** (kind, then code, ascending). Unlike `History`, `SearchQuery` has no `SortBy`/`OrderBy`.
- **A 404 from `Taxpayer` does not mean the company does not exist.** That registry reloads monthly, so a recently registered CNPJ is simply not in it yet. Do not build a validation rule on it.

`Taxpayer` has one method and keeps one: the registry holds the names and addresses of real people, so there is no search over it, by design.

## Dry run and DPS lookup

`Validate` takes the same `IssueRequest` as `Issue` and runs the API's checks without transmitting, numbering or charging. A document that would be refused is a result, not an error:

```go
result, err := client.Validate(req)
if err != nil {
    log.Fatal(err)
}
if !result.Valid {
    for _, f := range result.Errors {
        fmt.Println(f.Code, f.Field, f.Message)
    }
}
for _, w := range result.Warnings {
    fmt.Println(w.Code, w.Field, w.Message)
}
```

Any other refusal (malformed body, unknown client or item, credentials, rate limit) comes back as the error `Issue` would return.

`ConsultByDPS` reads an NFS-e by the DPS id, the `DocumentID` of an `OUTCOME_UNKNOWN` error, and answers like `Consult` (it may carry `status: "cancelled"`). The API answers 400 when the id is not this company's and 404 when the authority holds no note for it, meaning nothing was issued.

```go
note, err := client.ConsultByDPS(apiErr.DocumentID)
```

## Errors

- `*stackin.APIError` — the API responded with a non-2xx status (`StatusCode`, `Detail`) — a 401 here means `api_key` is missing, wrong, or was rotated (with `OAuth`, the renewed token was refused too). Every error above wraps one, and it also carries what the body says about the failure, zero when absent: `Code` (a rule code, an authority `cStat` or `CONNECTION_FAILED`/`OUTCOME_UNKNOWN`), `Field` (the request path of the offending value), `Retryable` (`*bool`, nil when the API did not say), `DocumentID` (the DPS id of an `OUTCOME_UNKNOWN` NFS-e, for `ConsultByDPS`), `SefazRejection`, `Expected` and `Received`. `Detail` is the message, not the raw JSON, when the body has one.
- `*stackin.CompanyRequiredError`, `*stackin.CompanyNotInScopeError`, `*stackin.InsufficientPermissionError` — the company or permission answers described under [Several companies on one credential](#several-companies-on-one-credential). Each wraps an `*APIError`.
- `*stackin.ClientAlreadyExistsError` — 409 `CLIENT_EXISTS`: `Clients.Create` or `Update` with a tax id or foreign id the company already has on another client. `ClientID` names that client. It wraps an `*APIError`.
- `*stackin.PaymentRequiredError` — any 402: the plan's allowance is spent and neither an overage price nor the account credit covers the call; `Detail` says why. It wraps an `*APIError`.
- `*stackin.RateLimitedError` — any 429. `RetryAfter` is the `Retry-After` header in seconds (derived from `RetryAt` when the header is missing); `Code` and `RetryAt` are set when the body carries them (`DISTRIBUTION_COOLDOWN` on `SyncReceived`). It wraps an `*APIError`.
- `*stackin.ClientInactiveError` — 422 `CLIENT_INACTIVE`: the saved client `ClientID` is deactivated; reactivate it first. It wraps an `*APIError`.
- `*stackin.ClientNotFoundError` — 404 `CLIENT_NOT_FOUND`: no saved client of this company has that id. It wraps an `*APIError`.
- `*stackin.ItemAlreadyExistsError` — 409 `ITEM_EXISTS`: `Items.Create`, `Upsert` or `Update` with a code (or external reference) the company already has on another item, active or not. `ItemID` names it and `Field` says which. It wraps an `*APIError`.
- `*stackin.ItemNotFoundError` — 404 `ITEM_NOT_FOUND`: no item of this company has that id. It wraps an `*APIError`.
- `*stackin.ItemInactiveError`, `*stackin.ItemKindMismatchError`, `*stackin.ItemTaxRequiredError`, `*stackin.ItemTaxRegimeMismatchError` — the 422 answers of `Issue` for a line with `ItemID`: the item is deactivated (`ITEM_INACTIVE`), is a service on an NF-e or a product on an NFS-e (`ITEM_KIND_MISMATCH`), has a tax situation that needs the line's own `Tax` (`ITEM_TAX_REQUIRED`), or has a CST/CSOSN that does not fit the company's tax regime (a CSOSN is for Simples Nacional, a CST for the rest) or an export CFOP (`ITEM_TAX_REGIME_MISMATCH`). `ItemID` names the item and, on the last three, `Index` the line. Each wraps an `*APIError`.
- `*stackin.ConnectionFailedError` — the API didn't respond (network/DNS/timeout).
- `*stackin.InvoiceError` — `Issue()`'s `Items` is empty, missing `NCM`/`CFOP` on an item for NFE, a missing/incomplete `RecipientAddress` on NFE, or any other check listed under [Checked before the request goes out](#checked-before-the-request-goes-out). Also `Stats()` with `days` outside 1–365, `Classify()` with a `Description` outside 3–500 characters, a `DocumentType` other than NFE/NFSE or a `RecipientState` that is not two letters, `FiscalReference.Cities()` with a `name` outside 2–100 characters or a `State` that is not two letters, `Webhooks.Create()` with a URL that is not `https://`, a secret outside 16–255 characters or an event name not in `WebhookEvents` (also `Webhooks.UpdateEvents()`), and an invoice or endpoint id that is empty, `.` or `..` (ids are escaped as one path segment).

Building the full fiscal document (issuer data, service code, tax groups, schema-accurate XML) is the API's job — configured once per company, not passed on every call.

## Examples

Runnable end-to-end programs in [`examples/nfe/`](examples/nfe/) and [`examples/nfse/`](examples/nfse/) — one program per field variant, from the bare minimum to every field filled. `examples/consult_invoice/`, `examples/cancel_invoice/`, and `examples/reissue_invoice/` cover the operations that act on an already-issued document. `examples/lookup_fiscal_reference/` and `examples/lookup_taxpayer/` cover the two read-only clients.
