package readmodel

import (
	"os"
	"strings"
	"testing"
)

func validModel() Model {
	return Model{
		SchemaVersion: SchemaVersion,
		Kind:          Kind,
		GeneratedAt:   "2026-04-01T06:00:00Z",
		Source: Source{
			Generation:     1,
			ManifestSha256: strings.Repeat("0", 64),
			PipelineCommit: "test",
		},
		Currency: "EUR",
		Months: []Month{{
			Month:      "2026-01",
			InCents:    1000,
			OutCents:   -400,
			NetCents:   600,
			Categories: []Category{{Slug: "food", Name: "Food", Cents: -400}},
			Expenses: []Expense{{
				Date: "2026-01-05", Merchant: "Shop", Category: "food", AmountCents: -400,
			}},
			Income: []Income{{
				Date: "2026-01-01", Source: "Employer", Category: "salary", AmountCents: 1000,
			}},
		}},
	}
}

func TestValidateAcceptsAValidModel(t *testing.T) {
	if err := Validate(validModel()); err != nil {
		t.Fatalf("valid model rejected: %v", err)
	}
}

// balloonCents is optional and part of totalCents: a purchase carrying one
// validates with the same remaining/progress as without, and one without
// (zero, omitted in JSON) validates too.
func TestValidateAcceptsBalloon(t *testing.T) {
	for _, balloon := range []int64{0, 100000, 399999} {
		model := validModel()
		model.Purchases = []Purchase{{ID: "car", Name: "Example Car", TotalCents: 400000,
			BalloonCents: balloon, PaidCents: 204000, RemainingCents: 196000,
			ProgressBps: 5100, Payments: 6}}
		if err := Validate(model); err != nil {
			t.Fatalf("balloonCents %d rejected: %v", balloon, err)
		}
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Model)
	}{
		{"schema version", func(m *Model) { m.SchemaVersion = 2 }},
		{"kind", func(m *Model) { m.Kind = "something-else" }},
		{"currency", func(m *Model) { m.Currency = "" }},
		{"generatedAt", func(m *Model) { m.GeneratedAt = "yesterday" }},
		{"generation", func(m *Model) { m.Source.Generation = 0 }},
		{"manifest hash", func(m *Model) { m.Source.ManifestSha256 = "abc" }},
		{"no months", func(m *Model) { m.Months = nil }},
		{"month format", func(m *Model) { m.Months[0].Month = "2026-1" }},
		{"month order", func(m *Model) {
			m.Months = append(m.Months, Month{Month: "2025-12", Categories: []Category{}})
		}},
		{"net", func(m *Model) { m.Months[0].NetCents = 1 }},
		{"negative income", func(m *Model) { m.Months[0].InCents = -1 }},
		{"positive outflow", func(m *Model) { m.Months[0].OutCents = 400 }},
		{"category sum", func(m *Model) { m.Months[0].Categories[0].Cents = -399 }},
		{"positive category", func(m *Model) {
			m.Months[0].Categories = append(m.Months[0].Categories, Category{Slug: "refund", Name: "Refund", Cents: 1})
		}},
		{"duplicate slug", func(m *Model) {
			m.Months[0].Categories = append(m.Months[0].Categories, Category{Slug: "food", Name: "Food again", Cents: 0})
		}},
		{"children sum mismatch", func(m *Model) {
			m.Months[0].Categories[0].Children = []Subcategory{{Slug: "groceries", Name: "Groceries", Cents: -399}}
		}},
		{"duplicate child slug", func(m *Model) {
			m.Months[0].Categories[0].Children = []Subcategory{
				{Slug: "groceries", Name: "Groceries", Cents: -200},
				{Slug: "groceries", Name: "Groceries again", Cents: -200},
			}
		}},
		{"empty child name", func(m *Model) {
			m.Months[0].Categories[0].Children = []Subcategory{{Slug: "groceries", Name: "", Cents: -400}}
		}},
		{"empty name", func(m *Model) { m.Months[0].Categories[0].Name = "" }},
		{"nested children sum mismatch", func(m *Model) {
			m.Months[0].Categories[0].Children = []Subcategory{{
				Slug: "groceries", Name: "Groceries", Cents: -400,
				Children: []Subcategory{{Slug: "beer", Name: "Beer", Cents: -399}},
			}}
		}},
		{"nested duplicate slug", func(m *Model) {
			m.Months[0].Categories[0].Children = []Subcategory{{
				Slug: "groceries", Name: "Groceries", Cents: -400,
				Children: []Subcategory{
					{Slug: "beer", Name: "Beer", Cents: -200},
					{Slug: "beer", Name: "Beer again", Cents: -200},
				},
			}}
		}},
		{"expense date format", func(m *Model) { m.Months[0].Expenses[0].Date = "05.01.2026" }},
		{"expense date outside month", func(m *Model) { m.Months[0].Expenses[0].Date = "2026-02-01" }},
		{"expense zero", func(m *Model) { m.Months[0].Expenses[0].AmountCents = 0 }},
		{"expense merchant", func(m *Model) { m.Months[0].Expenses[0].Merchant = "" }},
		{"expense sum", func(m *Model) { m.Months[0].Expenses[0].AmountCents = -399 }},
		{"negative balloon", func(m *Model) {
			m.Purchases = []Purchase{{ID: "car", Name: "Car", TotalCents: 400000, BalloonCents: -1,
				PaidCents: 204000, RemainingCents: 196000, ProgressBps: 5100, Payments: 6}}
		}},
		{"balloon is total", func(m *Model) {
			m.Purchases = []Purchase{{ID: "car", Name: "Car", TotalCents: 400000, BalloonCents: 400000,
				PaidCents: 204000, RemainingCents: 196000, ProgressBps: 5100, Payments: 6}}
		}},
		{"balloon over total", func(m *Model) {
			m.Purchases = []Purchase{{ID: "car", Name: "Car", TotalCents: 400000, BalloonCents: 400001,
				PaidCents: 204000, RemainingCents: 196000, ProgressBps: 5100, Payments: 6}}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := validModel()
			tc.mutate(&model)
			if err := Validate(model); err == nil {
				t.Fatal("invalid model accepted")
			}
		})
	}
}

func TestAssembleSortsAndRollsUp(t *testing.T) {
	meta := validModel().Source
	months := []MonthRow{
		// A month with only income is the one legitimate empty breakdown: its
		// outCents is 0, so no category rows are expected.
		{Month: "2026-02", InCents: 200, OutCents: 0, NetCents: 200},
		{Month: "2026-01", InCents: 100, OutCents: -40, NetCents: 60},
	}
	categories := []CategoryRow{
		{Month: "2026-01", Slug: "fun", Name: "Fun", PathSlugs: "fun", PathNames: "Fun", Cents: -10},
		{Month: "2026-01", Slug: "food", Name: "Food", PathSlugs: "food\x1fgroceries", PathNames: "Food\x1fGroceries", Cents: -30},
	}

	expenses := []ExpenseRow{
		{Month: "2026-01", Date: "2026-01-09", Merchant: "Shop", Category: "fun", AmountCents: -10},
		{Month: "2026-01", Date: "2026-01-02", Merchant: "Shop", Category: "food", AmountCents: -30},
	}
	income := []IncomeRow{
		{Month: "2026-01", Date: "2026-01-01", Source: "Employer", Category: "salary", AmountCents: 100},
		{Month: "2026-02", Date: "2026-02-01", Source: "Employer", Category: "salary", AmountCents: 200},
	}
	model := Assemble(meta, months, categories, expenses, income)

	if got := []string{model.Months[0].Month, model.Months[1].Month}; got[0] != "2026-01" || got[1] != "2026-02" {
		t.Fatalf("months not sorted: %v", got)
	}
	if model.Months[0].Categories[0].Slug != "food" {
		t.Fatalf("categories not sorted by spend: %+v", model.Months[0].Categories)
	}
	// A month with spending but no category rows must render as [] not null.
	if model.Months[1].Categories == nil || model.Months[1].Expenses == nil {
		t.Fatal("empty categories and expenses must be empty slices, not null")
	}
	if model.Months[0].Expenses[0].Date != "2026-01-02" {
		t.Fatalf("expenses not sorted by date: %+v", model.Months[0].Expenses)
	}
	if err := Validate(model); err != nil {
		t.Fatalf("assembled model rejected: %v", err)
	}
}

func TestAssembleGroupsChildrenUnderParent(t *testing.T) {
	meta := validModel().Source
	months := []MonthRow{{Month: "2026-01", InCents: 0, OutCents: -100, NetCents: -100}}
	categories := []CategoryRow{
		{Month: "2026-01", Slug: "transport", Name: "Transport", PathSlugs: "transport\x1fparking", PathNames: "Transport\x1fParking", Cents: -20},
		{Month: "2026-01", Slug: "transport", Name: "Transport", PathSlugs: "transport\x1ffuel", PathNames: "Transport\x1fFuel", Cents: -50},
		// Categorised directly at the top level: Assemble adds the
		// self-child so children still sum to the parent.
		{Month: "2026-01", Slug: "transport", Name: "Transport", PathSlugs: "transport", PathNames: "Transport", Cents: -30},
	}
	expenses := []ExpenseRow{
		{Month: "2026-01", Date: "2026-01-05", Merchant: "Shop", Category: "transport", AmountCents: -100},
	}
	model := Assemble(meta, months, categories, expenses, nil)

	if len(model.Months[0].Categories) != 1 {
		t.Fatalf("want one parent category, got %+v", model.Months[0].Categories)
	}
	parent := model.Months[0].Categories[0]
	if parent.Cents != -100 {
		t.Fatalf("parent cents %d, want -100", parent.Cents)
	}
	want := []string{"fuel", "transport", "parking"} // cents ascending
	if len(parent.Children) != len(want) {
		t.Fatalf("children %+v", parent.Children)
	}
	for i, slug := range want {
		if parent.Children[i].Slug != slug {
			t.Fatalf("children not sorted by cents: %+v", parent.Children)
		}
	}
	if err := Validate(model); err != nil {
		t.Fatalf("assembled model rejected: %v", err)
	}
}

func TestDecodeRejectsFloats(t *testing.T) {
	const doc = `{"schemaVersion":1,"kind":"finance.read-model","generatedAt":"2026-04-01T06:00:00Z",
		"source":{"generation":1,"manifestSha256":"` + "0000000000000000000000000000000000000000000000000000000000000000" + `","pipelineCommit":"t"},
		"currency":"EUR","months":[{"month":"2026-01","inCents":10.5,"outCents":0,"netCents":10,"categories":[]}]}`

	if _, err := Decode(strings.NewReader(doc)); err == nil {
		t.Fatal("a float amount was accepted; money must be integer cents")
	}
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	const doc = `{"schemaVersion":1,"kind":"finance.read-model","generatedAt":"2026-04-01T06:00:00Z",
		"source":{"generation":1,"manifestSha256":"` + "0000000000000000000000000000000000000000000000000000000000000000" + `","pipelineCommit":"t"},
		"currency":"EUR","balanceCents":1,"months":[]}`

	if _, err := Decode(strings.NewReader(doc)); err == nil {
		t.Fatal("an unknown field was accepted; the contract is strict")
	}
}

func TestFixtureIsValid(t *testing.T) {
	f, err := os.Open("../../fixtures/synthetic/read-model.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	model, err := Decode(f)
	if err != nil {
		t.Fatalf("synthetic fixture is invalid: %v", err)
	}
	if len(model.Months) < 3 {
		t.Fatalf("fixture has %d months, want at least 3", len(model.Months))
	}
}

func TestAssembleBuildsNestedTreeWithSelfChildren(t *testing.T) {
	meta := validModel().Source
	months := []MonthRow{{Month: "2026-01", InCents: 0, OutCents: -1000, NetCents: -1000}}
	// food-drink > groceries > beer, plus direct spending at groceries
	// and at the root: every level must still sum to its parent.
	categories := []CategoryRow{
		{Month: "2026-01", Slug: "food-drink", Name: "Food & Drink",
			PathSlugs: "food-drink\x1fgroceries\x1fbeer", PathNames: "Food & Drink\x1fGroceries\x1fBeer", Cents: -600},
		{Month: "2026-01", Slug: "food-drink", Name: "Food & Drink",
			PathSlugs: "food-drink\x1fgroceries", PathNames: "Food & Drink\x1fGroceries", Cents: -300},
		{Month: "2026-01", Slug: "food-drink", Name: "Food & Drink",
			PathSlugs: "food-drink", PathNames: "Food & Drink", Cents: -100},
	}
	expenses := []ExpenseRow{
		{Month: "2026-01", Date: "2026-01-05", Merchant: "Shop", Category: "food-drink", AmountCents: -1000},
	}
	model := Assemble(meta, months, categories, expenses, nil)
	if err := Validate(model); err != nil {
		t.Fatalf("assembled nested model rejected: %v", err)
	}

	root := model.Months[0].Categories[0]
	if root.Cents != -1000 || len(root.Children) != 2 {
		t.Fatalf("root %+v", root)
	}
	var groceries *Subcategory
	for i := range root.Children {
		if root.Children[i].Slug == "groceries" {
			groceries = &root.Children[i]
		}
		if root.Children[i].Slug == "food-drink" && root.Children[i].Cents != -100 {
			t.Fatalf("root self-child %+v, want -100", root.Children[i])
		}
	}
	if groceries == nil || groceries.Cents != -900 || len(groceries.Children) != 2 {
		t.Fatalf("groceries %+v", groceries)
	}
	seen := map[string]int64{}
	for _, child := range groceries.Children {
		seen[child.Slug] = child.Cents
	}
	if seen["beer"] != -600 || seen["groceries"] != -300 {
		t.Fatalf("groceries children %+v, want beer -600 and self-child -300", groceries.Children)
	}
}

// Arbitrary depth: travel > food-drink > groceries > beverages > beer
// must validate and keep children summing at every level.
func TestValidateDeepCategoryTree(t *testing.T) {
	leaf := Subcategory{Slug: "beer", Name: "Beer", Cents: -600}
	node := leaf
	for _, n := range []struct{ slug, name string }{
		{"beverages", "Beverages"}, {"groceries", "Groceries"},
		{"food-drink", "Food & Drink"}, {"travel", "Travel"},
	} {
		node = Subcategory{Slug: n.slug, Name: n.name, Cents: -600, Children: []Subcategory{node}}
	}
	m := Model{SchemaVersion: 1, Kind: Kind, GeneratedAt: "2026-12-17T00:00:00Z",
		Source:   Source{Generation: 1, ManifestSha256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		Currency: "EUR",
		Months: []Month{{Month: "2026-12", InCents: 0, OutCents: -600, NetCents: -600,
			Categories: []Category{{Slug: node.Slug, Name: node.Name, Cents: node.Cents, Children: node.Children}},
			Expenses: []Expense{{Date: "2026-12-17", Merchant: "Beach Bar", Category: "travel",
				CategoryPath:  []string{"travel", "food-drink", "groceries", "beverages", "beer"},
				CategoryNames: []string{"Travel", "Food & Drink", "Groceries", "Beverages", "Beer"},
				AmountCents:   -600}}}}}
	if err := Validate(m); err != nil {
		t.Fatalf("deep tree rejected: %v", err)
	}
}

// Arbitrary depth: travel > food-drink > groceries > beverages > beer
// must validate and keep children summing at every level.

func TestValidateSubscriptions(t *testing.T) {
	model := validModel()
	model.Subscriptions = []Subscription{{ID: "streaming", Name: "Example Streaming",
		PaidCents: 12345, Payments: 14, FirstPaidOn: "2025-01-15", LastPaidOn: "2026-03-15",
		CurrentRateCents: 899, Active: true}}
	if err := Validate(model); err != nil {
		t.Fatalf("valid subscription rejected: %v", err)
	}
	// A subscription id clashing with a purchase id is rejected.
	model.Purchases = []Purchase{{ID: "streaming", Name: "Example Car", TotalCents: 1000,
		PaidCents: 0, RemainingCents: 1000, ProgressBps: 0}}
	if err := Validate(model); err == nil {
		t.Fatal("id clash across purchases/subscriptions accepted")
	}
	// Progress fields on a subscription are unknown fields: strict decode
	// rejects them outright.
	doc := `{"schemaVersion":1,"kind":"finance.read-model","generatedAt":"2026-04-01T06:00:00Z",` +
		`"source":{"generation":1,"manifestSha256":"` + strings.Repeat("0", 64) + `","pipelineCommit":"test"},` +
		`"currency":"EUR","months":[],"subscriptions":[{"id":"s","name":"S","paidCents":1,"payments":1,"active":true,"totalCents":100}]}`
	if _, err := Decode(strings.NewReader(doc)); err == nil {
		t.Fatal("subscription with totalCents accepted")
	}
}
