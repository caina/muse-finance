// Package readmodel defines the v1 JSON document the Space renders, and the
// checks it must pass before a single byte is pushed. The contract lives in
// docs/read-model.md; this is the executable half of it.
package readmodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"time"
)

const (
	// SchemaVersion is the only version this code knows how to produce or
	// accept. A bump is a new Space build, not a patch.
	SchemaVersion = 1

	// Kind makes a wrong file fail loudly instead of rendering nothing.
	Kind = "finance.read-model"
)

var (
	monthPattern  = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
	datePattern   = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`)
	sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Model is the whole document.
type Model struct {
	SchemaVersion int     `json:"schemaVersion"`
	Kind          string  `json:"kind"`
	GeneratedAt   string  `json:"generatedAt"`
	Source        Source  `json:"source"`
	Currency      string  `json:"currency"`
	Months        []Month `json:"months"`
}

// Source stamps every figure with the canonical generation it came from, so a
// Space copy can be told apart from the ledger it was built from.
type Source struct {
	Generation     int64  `json:"generation"`
	ManifestSha256 string `json:"manifestSha256"`
	PipelineCommit string `json:"pipelineCommit"`
}

// Month is one row of the dashboard, small enough that the browser needs no
// second request to draw any window.
type Month struct {
	Month      string     `json:"month"`
	InCents    int64      `json:"inCents"`
	OutCents   int64      `json:"outCents"`
	NetCents   int64      `json:"netCents"`
	Categories []Category `json:"categories"`
	Expenses   []Expense  `json:"expenses"`
	Income     []Income   `json:"income"`
}

// Category is one top-level slice of the spending donut. Cents is usually
// negative (outflow is negative everywhere in this system) but can net
// positive in a refund-heavy month. Children is the drilldown breakdown:
// one row per child category present that month, summing exactly to Cents.
// Spending categorised directly at the top level appears as a child row
// carrying the parent slug/name. Children is always present; an empty
// array means no breakdown was supplied.
type Category struct {
	Slug     string        `json:"slug"`
	Name     string        `json:"name"`
	Cents    int64         `json:"cents"`
	Children []Subcategory `json:"children"`
}

// Subcategory is one child slice inside a Category, shown when the donut
// drills into its parent.
type Subcategory struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Cents int64  `json:"cents"`
}

// Expense is one line of the month's expense list, the column beside the donut.
type Expense struct {
	Date        string `json:"date"`
	Merchant    string `json:"merchant"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amountCents"`
}

// Income is one line of the month's income origin list, drawn under the
// Income total so the figure can be checked at a glance. AmountCents is
// positive and the lines sum to InCents.
type Income struct {
	Date        string `json:"date"`
	Source      string `json:"source"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amountCents"`
}

// MonthRow, CategoryRow and ExpenseRow are the shape the SQL returns, alias for
// alias.
// Quoted aliases in sql/*.sql keep the camelCase the contract requires.
type MonthRow struct {
	Month    string `json:"month"`
	InCents  int64  `json:"inCents"`
	OutCents int64  `json:"outCents"`
	NetCents int64  `json:"netCents"`
}

// CategoryRow is one (month, parent, child) group from categories.sql:
// Slug/Name are the top-level parent, ChildSlug/ChildName where the money
// sat, Cents the child's total. Assemble rolls children up into parents.
type CategoryRow struct {
	Month     string `json:"month"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	ChildSlug string `json:"childSlug"`
	ChildName string `json:"childName"`
	Cents     int64  `json:"cents"`
}

type IncomeRow struct {
	Month       string `json:"month"`
	Date        string `json:"date"`
	Source      string `json:"source"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amountCents"`
}

type ExpenseRow struct {
	Month       string `json:"month"`
	Date        string `json:"date"`
	Merchant    string `json:"merchant"`
	Category    string `json:"category"`
	AmountCents int64  `json:"amountCents"`
}

// Decode reads one strict document: unknown fields are an error, because a
// misspelled key in a push should fail here and not render an empty tile.
func Decode(r io.Reader) (Model, error) {
	var m Model
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Model{}, err
	}
	if dec.More() {
		return Model{}, errors.New("trailing data after the read model")
	}
	if err := Validate(m); err != nil {
		return Model{}, err
	}
	return m, nil
}

// Assemble turns the two query results into the document. Missing months are a
// bug in the SQL, not something to paper over: if a month has spending but no
// row, Validate will catch the sum mismatch.
func Assemble(meta Source, months []MonthRow, cats []CategoryRow, expenses []ExpenseRow, income []IncomeRow) Model {
	byMonth := make(map[string][]Category, len(months))
	parentAt := make(map[string]int, len(cats))
	for _, c := range cats {
		key := c.Month + "\x00" + c.Slug
		at, seen := parentAt[key]
		if !seen {
			byMonth[c.Month] = append(byMonth[c.Month], Category{
				Slug:     c.Slug,
				Name:     c.Name,
				Children: []Subcategory{},
			})
			at = len(byMonth[c.Month]) - 1
			parentAt[key] = at
		}
		parent := &byMonth[c.Month][at]
		parent.Cents += c.Cents
		parent.Children = append(parent.Children, Subcategory{
			Slug:  c.ChildSlug,
			Name:  c.ChildName,
			Cents: c.Cents,
		})
	}
	for month := range byMonth {
		for i := range byMonth[month] {
			children := byMonth[month][i].Children
			sort.Slice(children, func(a, b int) bool {
				if children[a].Cents != children[b].Cents {
					return children[a].Cents < children[b].Cents
				}
				return children[a].Slug < children[b].Slug
			})
		}
	}

	lines := make(map[string][]Expense, len(months))
	for _, e := range expenses {
		lines[e.Month] = append(lines[e.Month], Expense{
			Date:        e.Date,
			Merchant:    e.Merchant,
			Category:    e.Category,
			AmountCents: e.AmountCents,
		})
	}

	incomeLines := make(map[string][]Income, len(months))
	for _, e := range income {
		incomeLines[e.Month] = append(incomeLines[e.Month], Income{
			Date:        e.Date,
			Source:      e.Source,
			Category:    e.Category,
			AmountCents: e.AmountCents,
		})
	}

	model := Model{
		SchemaVersion: SchemaVersion,
		Kind:          Kind,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Source:        meta,
		Currency:      "EUR",
		Months:        make([]Month, 0, len(months)),
	}

	for _, row := range months {
		categories := byMonth[row.Month]
		sort.Slice(categories, func(i, j int) bool {
			if categories[i].Cents != categories[j].Cents {
				return categories[i].Cents < categories[j].Cents
			}
			return categories[i].Slug < categories[j].Slug
		})
		if categories == nil {
			categories = []Category{}
		}
		monthLines := lines[row.Month]
		sort.Slice(monthLines, func(i, j int) bool {
			if monthLines[i].Date != monthLines[j].Date {
				return monthLines[i].Date < monthLines[j].Date
			}
			return monthLines[i].AmountCents < monthLines[j].AmountCents
		})
		if monthLines == nil {
			monthLines = []Expense{}
		}
		monthIncome := incomeLines[row.Month]
		sort.Slice(monthIncome, func(i, j int) bool {
			if monthIncome[i].AmountCents != monthIncome[j].AmountCents {
				return monthIncome[i].AmountCents > monthIncome[j].AmountCents
			}
			return monthIncome[i].Date < monthIncome[j].Date
		})
		if monthIncome == nil {
			monthIncome = []Income{}
		}

		model.Months = append(model.Months, Month{
			Month:      row.Month,
			InCents:    row.InCents,
			OutCents:   row.OutCents,
			NetCents:   row.NetCents,
			Categories: categories,
			Expenses:   monthLines,
			Income:     monthIncome,
		})
	}

	sort.Slice(model.Months, func(i, j int) bool {
		return model.Months[i].Month < model.Months[j].Month
	})

	return model
}

// Validate is the gate every build and every verify passes through. The messages
// name the field, because a failure here means the SQL and the contract drifted.
func Validate(m Model) error {
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schemaVersion is %d, want %d", m.SchemaVersion, SchemaVersion)
	}
	if m.Kind != Kind {
		return fmt.Errorf("kind is %q, want %q", m.Kind, Kind)
	}
	if m.Currency == "" {
		return errors.New("currency is empty")
	}
	if _, err := time.Parse(time.RFC3339, m.GeneratedAt); err != nil {
		return fmt.Errorf("generatedAt %q is not RFC 3339: %w", m.GeneratedAt, err)
	}
	if m.Source.Generation < 1 {
		return fmt.Errorf("source.generation is %d, want >= 1", m.Source.Generation)
	}
	if !sha256Pattern.MatchString(m.Source.ManifestSha256) {
		return fmt.Errorf("source.manifestSha256 %q is not 64 lowercase hex", m.Source.ManifestSha256)
	}
	if len(m.Months) == 0 {
		return errors.New("months is empty: nothing to render")
	}

	prev := ""
	for i, month := range m.Months {
		if !monthPattern.MatchString(month.Month) {
			return fmt.Errorf("months[%d].month %q is not YYYY-MM", i, month.Month)
		}
		if month.Month <= prev {
			return fmt.Errorf("months[%d] %q is not after %q: months must ascend and not repeat", i, month.Month, prev)
		}
		prev = month.Month

		if month.InCents < 0 {
			return fmt.Errorf("%s: inCents is negative (%d)", month.Month, month.InCents)
		}
		if month.OutCents > 0 {
			return fmt.Errorf("%s: outCents is positive (%d); outflow is negative", month.Month, month.OutCents)
		}
		if month.NetCents != month.InCents+month.OutCents {
			return fmt.Errorf("%s: netCents %d is not inCents %d + outCents %d",
				month.Month, month.NetCents, month.InCents, month.OutCents)
		}

		var sum int64
		slugs := make(map[string]bool, len(month.Categories))
		for j, category := range month.Categories {
			if category.Slug == "" || category.Name == "" {
				return fmt.Errorf("%s: categories[%d] has an empty slug or name", month.Month, j)
			}
			if slugs[category.Slug] {
				return fmt.Errorf("%s: category %q appears twice", month.Month, category.Slug)
			}
			slugs[category.Slug] = true
			sum += category.Cents

			childSlugs := make(map[string]bool, len(category.Children))
			var childSum int64
			for k, child := range category.Children {
				if child.Slug == "" || child.Name == "" {
					return fmt.Errorf("%s: categories[%d].children[%d] has an empty slug or name", month.Month, j, k)
				}
				if childSlugs[child.Slug] {
					return fmt.Errorf("%s: category %q child %q appears twice", month.Month, category.Slug, child.Slug)
				}
				childSlugs[child.Slug] = true
				childSum += child.Cents
			}
			if len(category.Children) > 0 && childSum != category.Cents {
				return fmt.Errorf("%s: category %q children sum to %d, parent cents is %d",
					month.Month, category.Slug, childSum, category.Cents)
			}
		}
		if sum != month.OutCents {
			return fmt.Errorf("%s: categories sum to %d, outCents is %d", month.Month, sum, month.OutCents)
		}

		var listed int64
		for j, expense := range month.Expenses {
			listed += expense.AmountCents
			if !datePattern.MatchString(expense.Date) {
				return fmt.Errorf("%s: expenses[%d].date %q is not YYYY-MM-DD", month.Month, j, expense.Date)
			}
			if expense.Date[:7] != month.Month {
				return fmt.Errorf("%s: expenses[%d].date %q is outside the month", month.Month, j, expense.Date)
			}
			if expense.AmountCents == 0 {
				return fmt.Errorf("%s: expenses[%d] is zero", month.Month, j)
			}
			if expense.Merchant == "" || expense.Category == "" {
				return fmt.Errorf("%s: expenses[%d] has an empty merchant or category", month.Month, j)
			}
		}
		if listed != month.OutCents {
			return fmt.Errorf("%s: expenses sum to %d, outCents is %d", month.Month, listed, month.OutCents)
		}

		var incomeSum int64
		for j, line := range month.Income {
			incomeSum += line.AmountCents
			if !datePattern.MatchString(line.Date) || line.Date[:7] != month.Month {
				return fmt.Errorf("%s: income[%d].date %q is outside the month", month.Month, j, line.Date)
			}
			if line.AmountCents <= 0 {
				return fmt.Errorf("%s: income[%d] is not an inflow (%d)", month.Month, j, line.AmountCents)
			}
			if line.Source == "" || line.Category == "" {
				return fmt.Errorf("%s: income[%d] has an empty source or category", month.Month, j)
			}
		}
		if incomeSum != month.InCents {
			return fmt.Errorf("%s: income lines sum to %d, inCents is %d", month.Month, incomeSum, month.InCents)
		}
	}

	return nil
}
