package bank

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
)

const dedupSeparator = "\x1f"

// DedupKey is a row's identity within one account. Occurrence is part of it on
// purpose: two identical purchases on the same day are real, and a key without
// it silently discards the second.
func DedupKey(accountID string, row ParsedRow) string {
	digest := sha256.New()
	for _, part := range []string{
		accountID,
		row.BookedOn,
		strconv.FormatInt(row.AmountCents, 10),
		NormaliseText(row.Description),
		strconv.Itoa(row.Occurrence),
	} {
		digest.Write([]byte(part))
		digest.Write([]byte(dedupSeparator))
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// AssignOccurrences numbers rows that are identical in every field the dedup
// key covers, so the second of two identical purchases survives as its own row.
// The order comes from the row content, not the file order, so a re-export with
// the rows shuffled produces the same keys; identical lines fall back to their
// order in the file, which keeps a replay idempotent.
func AssignOccurrences(rows []ParsedRow) {
	groups := map[string][]int{}
	order := []string{}

	for i, row := range rows {
		key := occurrenceGroup(row)
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], i)
	}

	for _, key := range order {
		indexes := groups[key]
		sort.SliceStable(indexes, func(a, b int) bool {
			return occurrenceTieBreak(rows[indexes[a]]) < occurrenceTieBreak(rows[indexes[b]])
		})
		for position, index := range indexes {
			rows[index].Occurrence = position + 1
		}
	}
}

func occurrenceGroup(row ParsedRow) string {
	return row.BookedOn + dedupSeparator +
		strconv.FormatInt(row.AmountCents, 10) + dedupSeparator +
		NormaliseText(row.Description)
}

// occurrenceTieBreak is the rest of the row, so two lines that share a key but
// differ in counterparty or extra columns get a stable order.
func occurrenceTieBreak(row ParsedRow) string {
	extra, _ := json.Marshal(sortedMap(row.Extra))
	return row.Counterparty + dedupSeparator + string(extra)
}

func sortedMap(values map[string]string) []string {
	if values == nil {
		return nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+values[key])
	}
	return pairs
}
