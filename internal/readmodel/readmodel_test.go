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
		{"expense date format", func(m *Model) { m.Months[0].Expenses[0].Date = "05.01.2026" }},
		{"expense date outside month", func(m *Model) { m.Months[0].Expenses[0].Date = "2026-02-01" }},
		{"expense zero", func(m *Model) { m.Months[0].Expenses[0].AmountCents = 0 }},
		{"expense merchant", func(m *Model) { m.Months[0].Expenses[0].Merchant = "" }},
		{"expense sum", func(m *Model) { m.Months[0].Expenses[0].AmountCents = -399 }},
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
		{Month: "2026-01", Slug: "fun", Name: "Fun", ChildSlug: "fun", ChildName: "Fun", Cents: -10},
		{Month: "2026-01", Slug: "food", Name: "Food", ChildSlug: "groceries", ChildName: "Groceries", Cents: -30},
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
		{Month: "2026-01", Slug: "transport", Name: "Transport", ChildSlug: "parking", ChildName: "Parking", Cents: -20},
		{Month: "2026-01", Slug: "transport", Name: "Transport", ChildSlug: "fuel", ChildName: "Fuel", Cents: -50},
		// Categorised directly at the top level: child row carries the
		// parent slug/name so children still sum to the parent.
		{Month: "2026-01", Slug: "transport", Name: "Transport", ChildSlug: "transport", ChildName: "Transport", Cents: -30},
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
	if len(model.Months) != 3 {
		t.Fatalf("fixture has %d months, want 3", len(model.Months))
	}
}
