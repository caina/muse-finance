// Package push splits the read model into payloads for the Space's declared
// push action, plus a plan that says exactly what the agent must send.
//
// The action's payload limit is undocumented, so the unit is the month: one
// month per chunk is always a valid call, and a rejected chunk can be split
// again without changing the generation.
package push

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/caina/muse-finance/internal/readmodel"
)

// Chunk is one action argument, exactly the shape docs/space-build-request.md
// declares for `push_read_model`.
type Chunk struct {
	Generation     int64             `json:"generation"`
	ManifestSha256 string            `json:"manifestSha256"`
	ChunkIndex     int               `json:"chunkIndex"`
	ChunkCount     int               `json:"chunkCount"`
	Months         []readmodel.Month `json:"months"`
}

// PlanChunk records one file well enough to check it after the call.
type PlanChunk struct {
	File   string   `json:"file"`
	Months []string `json:"months"`
	Bytes  int      `json:"bytes"`
	Sha256 string   `json:"sha256"`
}

// Plan is the import checklist: what to send, in what order, and what to
// expect back.
type Plan struct {
	GeneratedAt    string      `json:"generatedAt"`
	Generation     int64       `json:"generation"`
	ManifestSha256 string      `json:"manifestSha256"`
	Months         int         `json:"months"`
	MonthsPerChunk int         `json:"monthsPerChunk"`
	Chunks         []PlanChunk `json:"chunks"`
}

// Split cuts the months into consecutive chunks. Every chunk carries the
// generation and manifest hash, because the action refuses a mixed-generation
// push.
func Split(model readmodel.Model, monthsPerChunk int) ([]Chunk, error) {
	if monthsPerChunk < 1 {
		return nil, fmt.Errorf("months-per-chunk is %d, want at least 1", monthsPerChunk)
	}
	if len(model.Months) == 0 {
		return nil, errors.New("the read model has no months to push")
	}

	count := (len(model.Months) + monthsPerChunk - 1) / monthsPerChunk
	chunks := make([]Chunk, 0, count)

	for i := 0; i < count; i++ {
		start := i * monthsPerChunk
		end := start + monthsPerChunk
		if end > len(model.Months) {
			end = len(model.Months)
		}
		chunks = append(chunks, Chunk{
			Generation:     model.Source.Generation,
			ManifestSha256: model.Source.ManifestSha256,
			ChunkIndex:     i,
			ChunkCount:     count,
			Months:         model.Months[start:end],
		})
	}

	return chunks, nil
}

// Write emits one file per chunk and the plan beside them.
func Write(dir string, chunks []Chunk, meta readmodel.Source, monthsPerChunk int) (Plan, error) {
	if len(chunks) == 0 {
		return Plan{}, errors.New("nothing to write: no chunks")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Plan{}, err
	}

	plan := Plan{
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
		Generation:     meta.Generation,
		ManifestSha256: meta.ManifestSha256,
		MonthsPerChunk: monthsPerChunk,
		Chunks:         make([]PlanChunk, 0, len(chunks)),
	}

	for _, chunk := range chunks {
		encoded, err := json.MarshalIndent(chunk, "", "  ")
		if err != nil {
			return Plan{}, err
		}
		encoded = append(encoded, '\n')

		name := fmt.Sprintf("chunk-%03d.json", chunk.ChunkIndex)
		if err := os.WriteFile(filepath.Join(dir, name), encoded, 0o600); err != nil {
			return Plan{}, err
		}

		sum := sha256.Sum256(encoded)
		months := make([]string, len(chunk.Months))
		for i, month := range chunk.Months {
			months[i] = month.Month
		}

		plan.Chunks = append(plan.Chunks, PlanChunk{
			File:   name,
			Months: months,
			Bytes:  len(encoded),
			Sha256: hex.EncodeToString(sum[:]),
		})
		plan.Months += len(chunk.Months)
	}

	encoded, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return Plan{}, err
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(filepath.Join(dir, "plan.json"), encoded, 0o600); err != nil {
		return Plan{}, err
	}

	return plan, nil
}
