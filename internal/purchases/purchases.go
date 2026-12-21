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
	"strings"

	"github.com/caina/muse-finance/internal/readmodel"
)

// Config is the declared file. It holds financial data and never enters the
// repository.
type Config struct {
	Purchases []Purchase `json:"purchases"`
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
	if purchase.Merchant != "" && !strings.EqualFold(row.Merchant, purchase.Merchant) {
		return false
	}
	if purchase.Category != "" {
		found := false
		for _, slug := range strings.Split(row.CategoryPath, "\x1f") {
			if slug == purchase.Category {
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
