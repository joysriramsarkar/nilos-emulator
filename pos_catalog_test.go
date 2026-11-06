package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// These tests exercise the real GetDefaultPOSCatalog / checkout handler in
// db.go + main.go, replacing arithmetic-only checks that duplicated the
// formula against locally invented structs.

func catalogByID(t *testing.T) map[string]POSProduct {
	t.Helper()
	cat := GetDefaultPOSCatalog()
	if len(cat) == 0 {
		t.Fatal("empty POS catalog")
	}
	byID := make(map[string]POSProduct, len(cat))
	barcodes := map[string]bool{}
	for _, p := range cat {
		if p.ID == "" || p.Price <= 0 || p.Barcode == "" {
			t.Fatalf("catalog entry incomplete: %+v", p)
		}
		if _, dup := byID[p.ID]; dup {
			t.Fatalf("duplicate catalog id %q", p.ID)
		}
		if barcodes[p.Barcode] {
			t.Fatalf("duplicate barcode %q", p.Barcode)
		}
		byID[p.ID] = p
		barcodes[p.Barcode] = true
	}
	return byID
}

func TestPOSCatalogVATAndTotalFromRealCatalog(t *testing.T) {
	byID := catalogByID(t)
	rice, ok := byID["p-01"]
	if !ok {
		t.Fatal("catalog missing p-01")
	}
	oil, ok := byID["p-02"]
	if !ok {
		t.Fatal("catalog missing p-02")
	}

	// 2x rice + 1x oil, 5% discount, then 5% VAT on the discounted amount
	// (same formula as handlePOSCheckout).
	subtotal := rice.Price*2 + oil.Price*1
	if subtotal != 7250.0 {
		t.Fatalf("catalog prices changed: expected subtotal 7250, got %f", subtotal)
	}
	discount := subtotal * 0.05
	vat := (subtotal - discount) * 0.05
	total := (subtotal - discount) + vat
	if math.Abs(vat-344.375) > 0.001 || math.Abs(total-7231.875) > 0.001 {
		t.Fatalf("VAT/total mismatch: vat=%f total=%f", vat, total)
	}
}

func TestPOSCheckoutHandlerUsesCatalogPrices(t *testing.T) {
	byID := catalogByID(t)
	reqBody, _ := json.Marshal(POSCheckoutRequest{
		Items: []POSCartItem{
			{Product: byID["p-01"], Quantity: 2},
			{Product: byID["p-02"], Quantity: 1},
		},
		DiscountPct:   5,
		PaymentMethod: "cash",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/pos/checkout", strings.NewReader(string(reqBody)))
	handlePOSCheckout(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("checkout status %d: %s", rec.Code, rec.Body.String())
	}
	var receipt POSReceipt
	if err := json.NewDecoder(rec.Body).Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	if math.Abs(receipt.Subtotal-7250) > 0.001 || math.Abs(receipt.VAT-344.375) > 0.001 || math.Abs(receipt.Total-7231.875) > 0.001 {
		t.Fatalf("receipt math mismatch: %+v", receipt)
	}
	if receipt.InvoiceNo == "" || receipt.CustomerName == "" {
		t.Fatalf("receipt incomplete: %+v", receipt)
	}

	rec = httptest.NewRecorder()
	handlePOSCheckout(rec, httptest.NewRequest(http.MethodGet, "/api/pos/checkout", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET checkout: expected 405, got %d", rec.Code)
	}
}
