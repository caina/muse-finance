// Package purchases turns the owner's declared long-term purchases into the
// read-model section: what each thing costs in full, what has been paid
// against it, and how close that is to done.
//
// The ledger cannot know a contract, so the total is owner-declared in a
// private file beside the ledger. Payments are recognised in the ledger by the
// category they sit in and/or the merchant they go to; they carry no link of
// their own, so a re-import or a re-split does not break the progress.
package purchases

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/caina/muse-finance/internal/readmodel"
)

// Config is the declared file. It holds financial data and never enters the
// repository.
type Config struct {
	Purchases     []Purchase     `json:"purchases"`
	Subscriptions []Subscription `json:"subscriptions,omitempty"`
}

// Subscription is an open-ended recurring payment declared in the same file:
// no total, no remaining — only the matcher that finds its payments.
// MerchantPrefixes matches any-of, case-insensitively, for statement names
// that carry a varying suffix (a shop name plus a per-charge code).
// Brand and NoteContains match at item level, inside a processor's charge:
// an app-store or payment-rail merchant aggregates many services into one
// statement name, so the service identity lives on the expense split (its
// brand, or the receipt note naming the item), not on the merchant. The
// matched amount is the split's amount, never the whole transaction, so
// other items in the same charge are not counted.
type Subscription struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Category         string   `json:"category,omitempty"`
	Merchant         string   `json:"merchant,omitempty"`
	MerchantPrefixes []string `json:"merchantPrefixes,omitempty"`
	Brand            string   `json:"brand,omitempty"`
	NoteContains     string   `json:"noteContains,omitempty"`
	StartedOn        string   `json:"startedOn,omitempty"`
	Note             string   `json:"note,omitempty"`
}

// Purchase is one thing being paid off, with the two ways its payments are
// recognised: a category slug (anywhere in the tree) and/or a merchant.
// BalloonCents is optional: the final lump sum still due at the end of the
// instalments. It is part of TotalCents, not on top of it, so it changes
// nothing about paid/remaining/progress — it only tells the UI how much of
// the tail is one lump rather than instalments.
type Purchase struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	TotalCents   int64  `json:"totalCents"`
	BalloonCents int64  `json:"balloonCents,omitempty"`
	Category     string `json:"category,omitempty"`
	Merchant     string `json:"merchant,omitempty"`
	StartedOn    string `json:"startedOn,omitempty"`
	Note         string `json:"note,omitempty"`
}

// Load reads and checks the declared file. Unknown fields are an error: a
// misspelled matcher would silently count nothing.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}

	var config Config
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}

	seen := map[string]bool{}
	for i, purchase := range config.Purchases {
		if purchase.ID == "" || purchase.Name == "" {
			return Config{}, fmt.Errorf("%s: purchases[%d] has an empty id or name", path, i)
		}
		if seen[purchase.ID] {
			return Config{}, fmt.Errorf("%s: purchase id %q appears twice", path, purchase.ID)
		}
		seen[purchase.ID] = true
		if purchase.TotalCents <= 0 {
			return Config{}, fmt.Errorf("%s: purchases[%d] totalCents is %d, want positive", path, i, purchase.TotalCents)
		}
		if purchase.BalloonCents < 0 || purchase.BalloonCents >= purchase.TotalCents {
			return Config{}, fmt.Errorf("%s: purchases[%d] balloonCents is %d, want 0 <= balloonCents < totalCents %d",
				path, i, purchase.BalloonCents, purchase.TotalCents)
		}
		if purchase.Category == "" && purchase.Merchant == "" {
			return Config{}, fmt.Errorf("%s: purchases[%d] needs a category or a merchant to recognise payments", path, i)
		}
	}

	for i, sub := range config.Subscriptions {
		if sub.ID == "" || sub.Name == "" {
			return Config{}, fmt.Errorf("%s: subscriptions[%d] has an empty id or name", path, i)
		}
		if seen[sub.ID] {
			return Config{}, fmt.Errorf("%s: id %q appears twice", path, sub.ID)
		}
		seen[sub.ID] = true
		if sub.Category == "" && sub.Merchant == "" && len(sub.MerchantPrefixes) == 0 &&
			sub.Brand == "" && sub.NoteContains == "" {
			return Config{}, fmt.Errorf("%s: subscriptions[%d] needs a category, merchant, brand or noteContains to recognise payments", path, i)
		}
		if sub.Brand != "" && strings.TrimSpace(sub.Brand) == "" {
			return Config{}, fmt.Errorf("%s: subscriptions[%d] has a blank brand", path, i)
		}
		if sub.NoteContains != "" && len(strings.TrimSpace(sub.NoteContains)) < 3 {
			return Config{}, fmt.Errorf("%s: subscriptions[%d] noteContains %q is too short to identify an item", path, i, sub.NoteContains)
		}
		for _, prefix := range sub.MerchantPrefixes {
			if strings.TrimSpace(prefix) == "" {
				return Config{}, fmt.Errorf("%s: subscriptions[%d] has an empty merchant prefix", path, i)
			}
		}
	}

	return config, nil
}

// Compute counts each purchase's payments from the ledger rows. A row may count
// for more than one purchase only if the owner declared them to overlap, which
// is the owner's call, not this code's.
func Compute(config Config, rows []readmodel.ExpenseRow) []readmodel.Purchase {
	out := make([]readmodel.Purchase, 0, len(config.Purchases))

	for _, purchase := range config.Purchases {
		var paid int64
		payments := 0
		last := ""

		for _, row := range rows {
			if !matches(purchase, row) {
				continue
			}
			paid += -row.AmountCents
			payments++
			if row.Date > last {
				last = row.Date
			}
		}
		if paid < 0 {
			paid = 0
		}

		remaining := purchase.TotalCents - paid
		if remaining < 0 {
			remaining = 0
		}
		bps := int((paid*10000 + purchase.TotalCents/2) / purchase.TotalCents)
		if bps > 10000 {
			bps = 10000
		}

		out = append(out, readmodel.Purchase{
			ID:             purchase.ID,
			Name:           purchase.Name,
			TotalCents:     purchase.TotalCents,
			BalloonCents:   purchase.BalloonCents,
			PaidCents:      paid,
			RemainingCents: remaining,
			ProgressBps:    bps,
			Payments:       payments,
			StartedOn:      purchase.StartedOn,
			LastPaidOn:     last,
			Note:           purchase.Note,
		})
	}

	return out
}

func matches(purchase Purchase, row readmodel.ExpenseRow) bool {
	return matchRow(purchase.Category, purchase.Merchant, nil, "", "", row)
}

// matchRow requires every declared criterion to hold (AND). Brand compares
// the split's brand case-insensitively; noteContains is a case-insensitive
// substring of the split's receipt note. A row without brand/note never
// matches those criteria, so an unidentified processor charge stays out.
func matchRow(category, merchant string, prefixes []string, brand, noteContains string, row readmodel.ExpenseRow) bool {
	if brand != "" {
		if row.Brand == nil || !strings.EqualFold(strings.TrimSpace(*row.Brand), strings.TrimSpace(brand)) {
			return false
		}
	}
	if noteContains != "" {
		if row.Note == nil || !strings.Contains(strings.ToLower(*row.Note), strings.ToLower(strings.TrimSpace(noteContains))) {
			return false
		}
	}
	if merchant != "" && !strings.EqualFold(row.Merchant, merchant) {
		return false
	}
	if len(prefixes) > 0 {
		found := false
		for _, prefix := range prefixes {
			if len(row.Merchant) >= len(prefix) && strings.EqualFold(row.Merchant[:len(prefix)], prefix) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if category != "" {
		found := false
		for _, slug := range strings.Split(row.CategoryPath, "\x1f") {
			if slug == category {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// ComputeSubscriptions totals each subscription's payments so far. There is
// no denominator, so no progress: paid, count, first/last, a current rate
// when detectable, and active inferred from how long ago the last payment
// was relative to the detected cadence. Order: active first by total
// descending, paused last.
func ComputeSubscriptions(config Config, rows []readmodel.ExpenseRow, asOf time.Time) []readmodel.Subscription {
	out := make([]readmodel.Subscription, 0, len(config.Subscriptions))

	for _, sub := range config.Subscriptions {
		var matched []readmodel.ExpenseRow
		for _, row := range rows {
			if matchRow(sub.Category, sub.Merchant, sub.MerchantPrefixes, sub.Brand, sub.NoteContains, row) {
				matched = append(matched, row)
			}
		}
		sort.Slice(matched, func(i, j int) bool { return matched[i].Date < matched[j].Date })

		var paid int64
		for _, row := range matched {
			paid += -row.AmountCents
		}
		if paid < 0 {
			paid = 0
		}

		payments := groupPayments(matched)
		entry := readmodel.Subscription{
			ID: sub.ID, Name: sub.Name, PaidCents: paid,
			Payments: len(payments), StartedOn: sub.StartedOn, Note: sub.Note,
		}
		if len(payments) > 0 {
			entry.FirstPaidOn = payments[0].Date
			entry.LastPaidOn = payments[len(payments)-1].Date
			entry.CurrentRateCents, entry.Active = rateAndActive(payments, asOf)
		}
		out = append(out, entry)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return out[i].PaidCents > out[j].PaidCents
	})
	return out
}

// groupPayments collapses item splits of one charge into one payment:
// a receipt itemising a plan into two lines is one payment of the summed
// amount, not two payments. Rows without a transaction id group by
// date+merchant.
func groupPayments(matched []readmodel.ExpenseRow) []readmodel.ExpenseRow {
	var out []readmodel.ExpenseRow
	index := map[string]int{}
	for _, row := range matched {
		key := row.TxnID
		if key == "" {
			key = row.Date + "\x1f" + row.Merchant
		}
		if i, ok := index[key]; ok {
			out[i].AmountCents += row.AmountCents
			continue
		}
		index[key] = len(out)
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// rateAndActive detects cadence from the median gap between payments.
// Current rate is the latest payment amount only when the last two agree
// on a monthly cadence — a one-off promo month must not pose as the rate,
// and a price rise shows once it repeats. Active means
// the last payment is within ~45 days for a monthly cadence, scaled by the
// detected cadence (1.5x), so an annual plan is not paused after a month.
func rateAndActive(matched []readmodel.ExpenseRow, asOf time.Time) (int64, bool) {
	dates := make([]time.Time, 0, len(matched))
	for _, row := range matched {
		if d, err := time.Parse("2006-01-02", row.Date); err == nil {
			dates = append(dates, d)
		}
	}
	if len(dates) == 0 {
		return 0, false
	}
	last := dates[len(dates)-1]

	cadenceDays := 30.0
	if len(dates) > 1 {
		gaps := make([]float64, 0, len(dates)-1)
		for i := 1; i < len(dates); i++ {
			gaps = append(gaps, dates[i].Sub(dates[i-1]).Hours()/24)
		}
		sort.Float64s(gaps)
		cadenceDays = gaps[len(gaps)/2]
		if cadenceDays <= 0 {
			cadenceDays = 30
		}
	}

	var rate int64
	latest := -matched[len(matched)-1].AmountCents
	monthly := cadenceDays >= 25 && cadenceDays <= 35
	agree := len(matched) > 1 && matched[len(matched)-1].AmountCents == matched[len(matched)-2].AmountCents
	if latest > 0 && monthly && agree {
		rate = latest
	}

	window := 45.0
	if scaled := cadenceDays * 1.5; scaled > window {
		window = scaled
	}
	ageDays := asOf.Sub(last).Hours() / 24
	return rate, ageDays <= window
}
