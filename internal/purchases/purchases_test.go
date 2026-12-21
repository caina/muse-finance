package purchases

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caina/muse-finance/internal/readmodel"
)

func write(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "purchases.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAccepts(t *testing.T) {
	path := write(t, `{"purchases":[{"id":"car","name":"Example Car","totalCents":400000,"category":"car-loan"}]}`)
	config, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Purchases) != 1 || config.Purchases[0].TotalCents != 400000 {
		t.Fatalf("config = %+v", config)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field": `{"purchases":[{"id":"car","name":"Car","totalCents":1,"category":"x","colour":"red"}]}`,
		"no matcher":    `{"purchases":[{"id":"car","name":"Car","totalCents":1}]}`,
		"zero total":    `{"purchases":[{"id":"car","name":"Car","totalCents":0,"category":"x"}]}`,
		"duplicate id":  `{"purchases":[{"id":"a","name":"A","totalCents":1,"category":"x"},{"id":"a","name":"B","totalCents":1,"category":"y"}]}`,
		"no name":       `{"purchases":[{"id":"car","name":"","totalCents":1,"category":"x"}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(write(t, body)); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}

func TestComputeCountsPayments(t *testing.T) {
	config := Config{Purchases: []Purchase{{
		ID: "car", Name: "Car", TotalCents: 400000, Category: "car-loan",
	}}}

	rows := []readmodel.ExpenseRow{
		{Date: "2026-01-25", CategoryPath: "car\x1fcar-loan", AmountCents: -34000, Merchant: "Example Bank"},
		{Date: "2026-02-25", CategoryPath: "car\x1fcar-loan", AmountCents: -34000, Merchant: "Example Bank"},
		// A refund nets against paid.
		{Date: "2026-02-26", CategoryPath: "car\x1fcar-loan", AmountCents: 4000, Merchant: "Example Bank"},
		// Different category, ignored.
		{Date: "2026-02-27", CategoryPath: "transport\x1fpuel", AmountCents: -5000, Merchant: "JET"},
	}

	out := Compute(config, rows)
	if len(out) != 1 {
		t.Fatalf("purchases = %d", len(out))
	}
	purchase := out[0]
	if purchase.PaidCents != 64000 {
		t.Fatalf("paid = %d, want 64000", purchase.PaidCents)
	}
	if purchase.Payments != 3 {
		t.Fatalf("payments = %d, want 3", purchase.Payments)
	}
	if purchase.LastPaidOn != "2026-02-26" {
		t.Fatalf("lastPaidOn = %q", purchase.LastPaidOn)
	}
	if purchase.RemainingCents != 336000 {
		t.Fatalf("remaining = %d", purchase.RemainingCents)
	}
	if purchase.ProgressBps != 1600 {
		t.Fatalf("progress = %d, want 1600", purchase.ProgressBps)
	}
}

func TestComputeCapsAtDone(t *testing.T) {
	config := Config{Purchases: []Purchase{{
		ID: "car", Name: "Car", TotalCents: 1000, Merchant: "Example Bank",
	}}}
	rows := []readmodel.ExpenseRow{
		{Date: "2026-01-01", CategoryPath: "x", AmountCents: -2000, Merchant: "example bank"},
	}

	out := Compute(config, rows)
	if out[0].RemainingCents != 0 || out[0].ProgressBps != 10000 {
		t.Fatalf("overpaid purchase = %+v", out[0])
	}
}

func TestComputeRequiresEveryMatcher(t *testing.T) {
	config := Config{Purchases: []Purchase{{
		ID: "car", Name: "Car", TotalCents: 1000, Category: "car-loan", Merchant: "Example Bank",
	}}}
	rows := []readmodel.ExpenseRow{
		{Date: "2026-01-01", CategoryPath: "car\x1fcar-loan", AmountCents: -500, Merchant: "Other Bank"},
		{Date: "2026-01-02", CategoryPath: "x", AmountCents: -500, Merchant: "Example Bank"},
	}
	if out := Compute(config, rows); out[0].Payments != 0 {
		t.Fatalf("a row matching only one matcher was counted: %+v", out[0])
	}
}
