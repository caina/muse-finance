package purchases

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestLoadAcceptsBalloon(t *testing.T) {
	path := write(t, `{"purchases":[{"id":"car","name":"Example Car","totalCents":400000,"balloonCents":100000,"category":"car-loan"}]}`)
	config, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Purchases[0].BalloonCents != 100000 {
		t.Fatalf("balloonCents = %d, want 100000", config.Purchases[0].BalloonCents)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field":    `{"purchases":[{"id":"car","name":"Car","totalCents":1,"category":"x","colour":"red"}]}`,
		"no matcher":       `{"purchases":[{"id":"car","name":"Car","totalCents":1}]}`,
		"zero total":       `{"purchases":[{"id":"car","name":"Car","totalCents":0,"category":"x"}]}`,
		"negative balloon": `{"purchases":[{"id":"car","name":"Car","totalCents":1000,"balloonCents":-1,"category":"x"}]}`,
		"balloon is total": `{"purchases":[{"id":"car","name":"Car","totalCents":1000,"balloonCents":1000,"category":"x"}]}`,
		"balloon over":     `{"purchases":[{"id":"car","name":"Car","totalCents":1000,"balloonCents":1001,"category":"x"}]}`,
		"duplicate id":     `{"purchases":[{"id":"a","name":"A","totalCents":1,"category":"x"},{"id":"a","name":"B","totalCents":1,"category":"y"}]}`,
		"no name":          `{"purchases":[{"id":"car","name":"","totalCents":1,"category":"x"}]}`,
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

// The balloon is part of the total, not on top of it: it is carried through
// untouched and paid/remaining/progress are computed exactly as without one.
func TestComputeCarriesBalloonUnchanged(t *testing.T) {
	config := Config{Purchases: []Purchase{{
		ID: "car", Name: "Car", TotalCents: 400000, BalloonCents: 100000, Category: "car-loan",
	}}}
	rows := []readmodel.ExpenseRow{
		{Date: "2026-01-25", CategoryPath: "car\x1fcar-loan", AmountCents: -204000, Merchant: "Example Bank"},
	}

	out := Compute(config, rows)
	if len(out) != 1 {
		t.Fatalf("purchases = %d", len(out))
	}
	purchase := out[0]
	if purchase.BalloonCents != 100000 {
		t.Fatalf("balloonCents = %d, want 100000", purchase.BalloonCents)
	}
	if purchase.PaidCents != 204000 || purchase.RemainingCents != 196000 || purchase.ProgressBps != 5100 {
		t.Fatalf("balloon changed the maths: %+v", purchase)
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

func TestLoadSubscriptions(t *testing.T) {
	path := write(t, `{"subscriptions":[{"id":"streaming","name":"Example Streaming","merchantPrefixes":["Example Streaming*","EXAMPLE STREAM"]}]}`)
	config, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Subscriptions) != 1 {
		t.Fatalf("subscriptions = %+v", config.Subscriptions)
	}
	cases := map[string]string{
		"total declared": `{"subscriptions":[{"id":"s","name":"S","totalCents":1000,"merchant":"M"}]}`,
		"progress field": `{"subscriptions":[{"id":"s","name":"S","progressBps":10,"merchant":"M"}]}`,
		"no matcher":     `{"subscriptions":[{"id":"s","name":"S"}]}`,
		"empty prefix":   `{"subscriptions":[{"id":"s","name":"S","merchantPrefixes":[""]}]}`,
		"id clash":       `{"purchases":[{"id":"x","name":"X","totalCents":1,"merchant":"M"}],"subscriptions":[{"id":"x","name":"S","merchant":"M"}]}`,
		"unknown field":  `{"subscriptions":[{"id":"s","name":"S","merchant":"M","colour":"red"}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(write(t, body)); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}

func TestComputeSubscriptions(t *testing.T) {
	config := Config{Subscriptions: []Subscription{
		{ID: "streaming", Name: "Example Streaming", MerchantPrefixes: []string{"Example Streaming*", "EXAMPLE STREAM"}},
		{ID: "news", Name: "Example News", Merchant: "Example News GmbH"},
	}}
	rows := []readmodel.ExpenseRow{
		{Date: "2026-01-15", Merchant: "Example Streaming*ABC123", AmountCents: -899},
		{Date: "2026-02-15", Merchant: "EXAMPLE STREAM DE*XYZ", AmountCents: -899},
		{Date: "2026-03-15", Merchant: "Example Streaming*DEF456", AmountCents: -999},
		// Refund nets against the total.
		{Date: "2026-03-16", Merchant: "Example Streaming*DEF456", AmountCents: 999},
		{Date: "2026-03-20", Merchant: "Example Streaming*GHI789", AmountCents: -999},
		{Date: "2026-04-20", Merchant: "Example Streaming*JKL012", AmountCents: -999},
		{Date: "2025-01-10", Merchant: "Example News GmbH", AmountCents: -499},
		{Date: "2025-02-10", Merchant: "Example News GmbH", AmountCents: -499},
		{Date: "2026-03-21", Merchant: "Other Shop", AmountCents: -500},
	}
	asOf, _ := time.Parse("2006-01-02", "2026-04-25")
	out := ComputeSubscriptions(config, rows, asOf)
	if len(out) != 2 {
		t.Fatalf("subscriptions = %d", len(out))
	}
	// Active first, paused last.
	streaming, news := out[0], out[1]
	if streaming.ID != "streaming" || !streaming.Active {
		t.Fatalf("first = %+v", streaming)
	}
	if streaming.PaidCents != 3796 || streaming.Payments != 6 {
		t.Fatalf("streaming paid/payments = %d/%d, want 3796/6", streaming.PaidCents, streaming.Payments)
	}
	if streaming.FirstPaidOn != "2026-01-15" || streaming.LastPaidOn != "2026-04-20" {
		t.Fatalf("streaming dates = %q..%q", streaming.FirstPaidOn, streaming.LastPaidOn)
	}
	if streaming.CurrentRateCents != 999 {
		t.Fatalf("rate = %d, want 999 (price rise shows as new rate)", streaming.CurrentRateCents)
	}
	if news.Active {
		t.Fatalf("news should be paused: %+v", news)
	}
}

// A subscription billed through an app store: the merchant is the store for
// every service, so identity is the split's brand/note and the counted amount
// is the split, not the whole aggregated charge.
func TestComputeSubscriptionsItemLevel(t *testing.T) {
	str := func(s string) *string { return &s }
	config := Config{Subscriptions: []Subscription{
		{ID: "language", Name: "Example Language", Merchant: "Example App Store", Brand: "Example Language"},
		{ID: "music", Name: "Example Music", NoteContains: "example music"},
	}}
	rows := []readmodel.ExpenseRow{
		// Aggregated charge split two ways: only the language split counts.
		{Date: "2025-12-20", Merchant: "Example App Store", Brand: str("Example Language"), AmountCents: -8999},
		{Date: "2025-12-20", Merchant: "Example App Store", Brand: str("Example Game"), AmountCents: -499},
		// Same merchant, unidentified split: stays out.
		{Date: "2026-06-20", Merchant: "Example App Store", AmountCents: -3741},
		{Date: "2026-12-17", Merchant: "Example App Store", Brand: str("example language"), Note: str("Example Language (annual)"), AmountCents: -8999},
		// Brand matches but merchant does not: AND semantics keep it out.
		{Date: "2026-12-18", Merchant: "Other Store", Brand: str("Example Language"), AmountCents: -8999},
		{Date: "2026-01-05", Merchant: "Example App Store", Note: str("Example Music monthly"), AmountCents: -1099},
		{Date: "2026-02-05", Merchant: "Example App Store", Note: str("EXAMPLE MUSIC monthly"), AmountCents: -1099},
	}
	asOf, _ := time.Parse("2006-01-02", "2026-12-23")
	out := ComputeSubscriptions(config, rows, asOf)
	byID := map[string]readmodel.Subscription{}
	for _, s := range out {
		byID[s.ID] = s
	}
	language := byID["language"]
	if language.PaidCents != 17998 || language.Payments != 2 {
		t.Fatalf("language paid/payments = %d/%d, want 17998/2", language.PaidCents, language.Payments)
	}
	if !language.Active {
		t.Fatalf("annual language plan should be active: %+v", language)
	}
	music := byID["music"]
	if music.PaidCents != 2198 || music.Payments != 2 {
		t.Fatalf("music paid/payments = %d/%d, want 2198/2", music.PaidCents, music.Payments)
	}
}

func TestLoadSubscriptionsItemLevel(t *testing.T) {
	path := write(t, `{"subscriptions":[{"id":"language","name":"Example Language","merchant":"Example App Store","brand":"Example Language"}]}`)
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"blank brand":      `{"subscriptions":[{"id":"s","name":"S","brand":"  "}]}`,
		"short note match": `{"subscriptions":[{"id":"s","name":"S","noteContains":"ab"}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(write(t, body)); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}

// A receipt itemising one charge into plan lines is one payment of the
// summed amount; provisional merchant name and bank rail name both match
// via prefixes without double-counting.
func TestComputeSubscriptionsSplitChargeIsOnePayment(t *testing.T) {
	config := Config{Subscriptions: []Subscription{
		{ID: "stream", Name: "Example Stream", MerchantPrefixes: []string{"PAYPAL *EXAMPLESTREAM", "ExampleStream"}},
	}}
	rows := []readmodel.ExpenseRow{
		{TxnID: "a", Date: "2026-11-25", Merchant: "PAYPAL *EXAMPLESTREAM", AmountCents: -699},
		{TxnID: "b", Date: "2026-12-24", Merchant: "ExampleStream", AmountCents: -699},
		{TxnID: "b", Date: "2026-12-24", Merchant: "ExampleStream", AmountCents: -400},
	}
	asOf, _ := time.Parse("2006-01-02", "2026-12-24")
	out := ComputeSubscriptions(config, rows, asOf)
	if len(out) != 1 || out[0].PaidCents != 1798 || out[0].Payments != 2 || out[0].LastPaidOn != "2026-12-24" {
		t.Fatalf("split charge = %+v, want paid 1798 payments 2", out)
	}
}
