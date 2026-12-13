package push

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caina/muse-finance/internal/readmodel"
)

func modelWithMonths(t *testing.T, months int) readmodel.Model {
	t.Helper()

	model := readmodel.Model{
		SchemaVersion: readmodel.SchemaVersion,
		Kind:          readmodel.Kind,
		GeneratedAt:   "2026-04-01T06:00:00Z",
		Source: readmodel.Source{
			Generation:     7,
			ManifestSha256: strings.Repeat("0", 64),
			PipelineCommit: "test",
		},
		Currency: "EUR",
	}

	for i := 0; i < months; i++ {
		model.Months = append(model.Months, readmodel.Month{
			Month:      "2026-" + twoDigits(i+1),
			InCents:    1000,
			OutCents:   -400,
			NetCents:   600,
			Categories: []readmodel.Category{{Slug: "food", Name: "Food", Cents: -400}},
			Expenses: []readmodel.Expense{{
				Date: "2026-" + twoDigits(i+1) + "-05", Merchant: "Shop", Category: "food", AmountCents: -400,
			}},
		})
	}

	return model
}

func twoDigits(n int) string { return fmt.Sprintf("%02d", n) }

func TestSplitCoversEveryMonthOnce(t *testing.T) {
	model := modelWithMonths(t, 5)

	chunks, err := Split(model, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 3 {
		t.Fatalf("chunks = %d, want 3", len(chunks))
	}
	if len(chunks[0].Months) != 2 || len(chunks[2].Months) != 1 {
		t.Fatalf("chunk sizes are %d and %d", len(chunks[0].Months), len(chunks[2].Months))
	}

	seen := map[string]int{}
	for _, chunk := range chunks {
		for _, month := range chunk.Months {
			seen[month.Month]++
		}
	}
	if len(seen) != 5 {
		t.Fatalf("months covered = %d, want 5", len(seen))
	}
	for month, count := range seen {
		if count != 1 {
			t.Fatalf("%s appears %d times", month, count)
		}
	}
	if chunks[0].ChunkCount != 3 || chunks[0].Generation != 7 {
		t.Fatalf("chunk header is wrong: %+v", chunks[0])
	}
}

func TestSplitRejects(t *testing.T) {
	if _, err := Split(modelWithMonths(t, 2), 0); err == nil {
		t.Fatal("months-per-chunk 0 accepted")
	}
	if _, err := Split(modelWithMonths(t, 0), 1); err == nil {
		t.Fatal("an empty model was accepted")
	}
}

func TestWriteEmitsFilesAndPlan(t *testing.T) {
	model := modelWithMonths(t, 3)
	chunks, err := Split(model, 2)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	plan, err := Write(dir, chunks, model.Source, 2)
	if err != nil {
		t.Fatal(err)
	}

	if plan.Months != 3 || len(plan.Chunks) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Chunks[0].Months[0] != "2026-01" || plan.Chunks[1].Months[0] != "2026-03" {
		t.Fatalf("plan months = %+v", plan.Chunks)
	}

	for _, entry := range plan.Chunks {
		raw, err := os.ReadFile(filepath.Join(dir, entry.File))
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) != entry.Bytes {
			t.Fatalf("%s: bytes = %d, plan says %d", entry.File, len(raw), entry.Bytes)
		}

		var chunk Chunk
		if err := json.Unmarshal(raw, &chunk); err != nil {
			t.Fatalf("%s is not a chunk: %v", entry.File, err)
		}
		if chunk.ManifestSha256 != model.Source.ManifestSha256 {
			t.Fatalf("%s lost the manifest hash", entry.File)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reread Plan
	if err := json.Unmarshal(raw, &reread); err != nil {
		t.Fatalf("plan is not valid json: %v", err)
	}
	if reread.Chunks[1].Sha256 != plan.Chunks[1].Sha256 {
		t.Fatal("plan round-trip lost a checksum")
	}
}
