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
	"strings"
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
	SchemaVersion int            `json:"schemaVersion"`
	Kind          string         `json:"kind"`
	GeneratedAt   string         `json:"generatedAt"`
	Source        Source         `json:"source"`
	Currency      string         `json:"currency"`
	Months        []Month        `json:"months"`
	Purchases     []Purchase     `json:"purchases,omitempty"`
	Subscriptions []Subscription `json:"subscriptions,omitempty"`
}

// Purchase is a long-term thing being paid off: the full price, what has been
// paid so far, and how close that is to done. It is owner-declared (the ledger
// cannot know a contract) and computed by the pipeline from the ledger rows.
// BalloonCents is optional (omitted when zero): the final lump sum due at the
// end, part of TotalCents rather than on top of it. RemainingCents includes
// the unpaid balloon and ProgressBps is still paid over the whole total.
type Purchase struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	TotalCents     int64  `json:"totalCents"`
	BalloonCents   int64  `json:"balloonCents,omitempty"`
	PaidCents      int64  `json:"paidCents"`
	RemainingCents int64  `json:"remainingCents"`
	ProgressBps    int    `json:"progressBps"`
	Payments       int    `json:"payments"`
	StartedOn      string `json:"startedOn,omitempty"`
	LastPaidOn     string `json:"lastPaidOn,omitempty"`
	Note           string `json:"note,omitempty"`
}

// Subscription is an open-ended recurring payment: no total, no remaining,
// no progress — only what it has cost so far. Declaring a total for one is a
// validation error (strict decoding rejects the unknown field): a
// subscription with progress is a purchase declared in the wrong list.
type Subscription struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	PaidCents        int64  `json:"paidCents"`
	Payments         int    `json:"payments"`
	FirstPaidOn      string `json:"firstPaidOn,omitempty"`
	LastPaidOn       string `json:"lastPaidOn,omitempty"`
	CurrentRateCents int64  `json:"currentRateCents,omitempty"`
	Active           bool   `json:"active"`
	StartedOn        string `json:"startedOn,omitempty"`
	Note             string `json:"note,omitempty"`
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
// drills into its parent. Children recurses: groceries inside food-drink
// can itself break into beer, dairy, sweets, so the drilldown can walk
// the whole category tree. Children is omitted on a leaf. At every level
// the children sum exactly to the parent; spending categorised directly
// at a parent that also has children appears as a self-child carrying the
// parent slug/name.
type Subcategory struct {
	Slug     string        `json:"slug"`
	Name     string        `json:"name"`
	Cents    int64         `json:"cents"`
	Children []Subcategory `json:"children,omitempty"`
}

// Expense is one line of the month's expense list, the column beside the donut.
type Expense struct {
	// TxnID groups splits of one transaction; the overview list renders
	// one row per transaction with the total, not one row per item.
	TxnID    string `json:"txnId,omitempty"`
	Date     string `json:"date"`
	Merchant string `json:"merchant"`
	Category string `json:"category"`
	// CategoryPath is the full slug path root-first, e.g.
	// ["food-drink", "groceries", "beer"], so drilldown transaction
	// lists can filter at any depth.
	CategoryPath []string `json:"categoryPath,omitempty"`
	// Detail fields for the transaction detail view: what was bought.
	CategoryNames  []string `json:"categoryNames,omitempty"`
	Note           string   `json:"note,omitempty"`
	Quantity       string   `json:"quantity,omitempty"`
	Unit           string   `json:"unit,omitempty"`
	UnitPriceCents *int64   `json:"unitPriceCents,omitempty"`
	Origin         string   `json:"origin,omitempty"`
	Brand          string   `json:"brand,omitempty"`
	AmountCents    int64    `json:"amountCents"`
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

// CategoryRow is one (month, category path) group from categories.sql:
// Slug/Name are the top-level parent, PathSlugs/PathNames the full path
// from the root down to the category the money sat in (unit-separator
// joined, root first), Cents that node's direct total. Assemble builds
// the recursive tree and rolls every node up into its ancestors.
type CategoryRow struct {
	Month     string `json:"month"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	PathSlugs string `json:"pathSlugs"`
	PathNames string `json:"pathNames"`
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
	Month          string  `json:"month"`
	TxnID          string  `json:"txnId"`
	Date           string  `json:"date"`
	Merchant       string  `json:"merchant"`
	Category       string  `json:"category"`
	CategoryPath   string  `json:"categoryPath"`
	CategoryNames  string  `json:"categoryNames"`
	Note           *string `json:"note"`
	Quantity       *string `json:"quantity"`
	Unit           *string `json:"unit"`
	UnitPriceCents *int64  `json:"unitPriceCents"`
	Origin         *string `json:"origin"`
	Brand          *string `json:"brand"`
	AmountCents    int64   `json:"amountCents"`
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
	rootAt := make(map[string]int, len(cats))
	for _, c := range cats {
		key := c.Month + "\x00" + c.Slug
		at, seen := rootAt[key]
		if !seen {
			byMonth[c.Month] = append(byMonth[c.Month], Category{
				Slug:     c.Slug,
				Name:     c.Name,
				Children: []Subcategory{},
			})
			at = len(byMonth[c.Month]) - 1
			rootAt[key] = at
		}
		root := &byMonth[c.Month][at]
		root.Cents += c.Cents

		// Walk the path below the root, creating nodes as needed. Every
		// ancestor accumulates the row; the node the money sat in also
		// records it as direct spending for the self-child rule.
		slugs := strings.Split(c.PathSlugs, "\x1f")
		names := strings.Split(c.PathNames, "\x1f")
		children := &root.Children
		for depth := 1; depth < len(slugs); depth++ {
			name := slugs[depth]
			if depth < len(names) {
				name = names[depth]
			}
			at := -1
			for i := range *children {
				if (*children)[i].Slug == slugs[depth] {
					at = i
					break
				}
			}
			if at < 0 {
				*children = append(*children, Subcategory{Slug: slugs[depth], Name: name})
				at = len(*children) - 1
			}
			node := &(*children)[at]
			node.Cents += c.Cents
			children = &node.Children
		}
	}
	for month := range byMonth {
		for i := range byMonth[month] {
			root := &byMonth[month][i]
			root.Children = finishChildren(root.Slug, root.Name, root.Cents, root.Children)
		}
	}

	lines := make(map[string][]Expense, len(months))
	for _, e := range expenses {
		var path []string
		if e.CategoryPath != "" {
			path = strings.Split(e.CategoryPath, "\x1f")
		}
		var names []string
		if e.CategoryNames != "" {
			names = strings.Split(e.CategoryNames, "\x1f")
		}
		str := func(v *string) string {
			if v == nil {
				return ""
			}
			return *v
		}
		lines[e.Month] = append(lines[e.Month], Expense{
			TxnID: e.TxnID, Date: e.Date, Merchant: e.Merchant, Category: e.Category,
			CategoryPath: path, CategoryNames: names, Note: str(e.Note),
			Quantity: str(e.Quantity), Unit: str(e.Unit), UnitPriceCents: e.UnitPriceCents,
			Origin: str(e.Origin), Brand: str(e.Brand), AmountCents: e.AmountCents,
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

// finishChildren applies the self-child rule at one level and recurses:
// when a node has children and also direct spending (its cents minus its
// children's), the direct part becomes a self-child so children sum to
// the parent. A childless root still gets its self-child, preserving the
// always-present children array; a childless subcategory stays a leaf.
func finishChildren(slug, name string, cents int64, children []Subcategory) []Subcategory {
	for i := range children {
		child := &children[i]
		if len(child.Children) > 0 {
			child.Children = finishChildren(child.Slug, child.Name, child.Cents, child.Children)
		}
	}
	var childSum int64
	for _, child := range children {
		childSum += child.Cents
	}
	if direct := cents - childSum; direct != 0 || len(children) == 0 {
		children = append(children, Subcategory{Slug: slug, Name: name, Cents: direct})
	}
	sort.Slice(children, func(a, b int) bool {
		if children[a].Cents != children[b].Cents {
			return children[a].Cents < children[b].Cents
		}
		return children[a].Slug < children[b].Slug
	})
	return children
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

			if err := validateChildren(month.Month, category.Slug, category.Cents, category.Children); err != nil {
				return err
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

	purchaseIDs := make(map[string]bool, len(m.Purchases))
	for i, purchase := range m.Purchases {
		if purchase.ID == "" || purchase.Name == "" {
			return fmt.Errorf("purchases[%d] has an empty id or name", i)
		}
		if purchaseIDs[purchase.ID] {
			return fmt.Errorf("purchases[%d] id %q appears twice", i, purchase.ID)
		}
		purchaseIDs[purchase.ID] = true
		if purchase.TotalCents <= 0 {
			return fmt.Errorf("purchases[%d] totalCents is %d, want positive", i, purchase.TotalCents)
		}
		if purchase.BalloonCents < 0 || purchase.BalloonCents >= purchase.TotalCents {
			return fmt.Errorf("purchases[%d] balloonCents is %d, want 0 <= balloonCents < totalCents %d",
				i, purchase.BalloonCents, purchase.TotalCents)
		}
		if purchase.PaidCents < 0 {
			return fmt.Errorf("purchases[%d] paidCents is negative", i)
		}
		wantRemaining := purchase.TotalCents - purchase.PaidCents
		if wantRemaining < 0 {
			wantRemaining = 0
		}
		if purchase.RemainingCents != wantRemaining {
			return fmt.Errorf("purchases[%d] remainingCents is %d, want %d", i, purchase.RemainingCents, wantRemaining)
		}
		wantBps := int((purchase.PaidCents*10000 + purchase.TotalCents/2) / purchase.TotalCents)
		if wantBps > 10000 {
			wantBps = 10000
		}
		if purchase.ProgressBps != wantBps {
			return fmt.Errorf("purchases[%d] progressBps is %d, want %d", i, purchase.ProgressBps, wantBps)
		}
	}

	for i, sub := range m.Subscriptions {
		if sub.ID == "" || sub.Name == "" {
			return fmt.Errorf("subscriptions[%d] has an empty id or name", i)
		}
		if purchaseIDs[sub.ID] {
			return fmt.Errorf("subscriptions[%d] id %q appears twice", i, sub.ID)
		}
		purchaseIDs[sub.ID] = true
		if sub.PaidCents < 0 {
			return fmt.Errorf("subscriptions[%d] paidCents is negative", i)
		}
		if sub.Payments < 0 {
			return fmt.Errorf("subscriptions[%d] payments is negative", i)
		}
		if sub.CurrentRateCents < 0 {
			return fmt.Errorf("subscriptions[%d] currentRateCents is negative", i)
		}
		for _, date := range []string{sub.FirstPaidOn, sub.LastPaidOn} {
			if date != "" && !datePattern.MatchString(date) {
				return fmt.Errorf("subscriptions[%d] date %q is not YYYY-MM-DD", i, date)
			}
		}
		if sub.FirstPaidOn != "" && sub.LastPaidOn != "" && sub.FirstPaidOn > sub.LastPaidOn {
			return fmt.Errorf("subscriptions[%d] firstPaidOn is after lastPaidOn", i)
		}
	}

	return nil
}

// validateChildren checks one level of the category tree and recurses:
// non-empty slug/name, unique slugs among siblings, and children summing
// exactly to the parent whenever a breakdown is present.
func validateChildren(month, parentSlug string, parentCents int64, children []Subcategory) error {
	slugs := make(map[string]bool, len(children))
	var sum int64
	for i, child := range children {
		if child.Slug == "" || child.Name == "" {
			return fmt.Errorf("%s: category %q children[%d] has an empty slug or name", month, parentSlug, i)
		}
		if slugs[child.Slug] {
			return fmt.Errorf("%s: category %q child %q appears twice", month, parentSlug, child.Slug)
		}
		slugs[child.Slug] = true
		sum += child.Cents
		if err := validateChildren(month, child.Slug, child.Cents, child.Children); err != nil {
			return err
		}
	}
	if len(children) > 0 && sum != parentCents {
		return fmt.Errorf("%s: category %q children sum to %d, parent cents is %d",
			month, parentSlug, sum, parentCents)
	}
	return nil
}
