// Package mock generates local sample batches with configurable
// population proportions, so group behaviour and drift can be exercised
// without real data.
package mock

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"sort"

	"driftctl/internal/state"
)

// Config is the JSON mock configuration. GroupShares and SourceShares
// are proportions and must sum (roughly) to 1; PosRate gives the
// positive-label probability per group.
type Config struct {
	Seed         int64              `json:"seed"`
	Count        int                `json:"count"`
	Batch        string             `json:"batch"`
	IDPrefix     string             `json:"idPrefix"`
	GroupShares  map[string]float64 `json:"groupShares"`
	SourceShares map[string]float64 `json:"sourceShares"`
	PosRate      map[string]float64 `json:"posRate"`
	PosLabel     string             `json:"posLabel"`
	NegLabel     string             `json:"negLabel"`
}

// LoadConfig reads a mock config file.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read mock config: %w", err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("parse mock config %s: %w", path, err)
	}
	return c, nil
}

// Generate builds the sample list for one mock batch.
func Generate(c Config) ([]state.Sample, error) {
	if c.Count <= 0 {
		return nil, fmt.Errorf("mock count must be positive")
	}
	if err := checkShares("groupShares", c.GroupShares); err != nil {
		return nil, err
	}
	if err := checkShares("sourceShares", c.SourceShares); err != nil {
		return nil, err
	}
	pos, neg := c.PosLabel, c.NegLabel
	if pos == "" {
		pos = "pos"
	}
	if neg == "" {
		neg = "neg"
	}
	prefix := c.IDPrefix
	if prefix == "" {
		prefix = c.Batch + "-"
	}
	rng := rand.New(rand.NewSource(c.Seed))
	groups := weightedKeys(c.GroupShares)
	sources := weightedKeys(c.SourceShares)
	out := make([]state.Sample, 0, c.Count)
	for i := 0; i < c.Count; i++ {
		g := pick(rng, groups, c.GroupShares)
		src := pick(rng, sources, c.SourceShares)
		label := neg
		if rng.Float64() < c.PosRate[g] {
			label = pos
		}
		out = append(out, state.Sample{
			ID:     fmt.Sprintf("%s%05d", prefix, i+1),
			Source: src,
			Group:  g,
			Label:  label,
			Weight: 1,
			Batch:  c.Batch,
			Active: true,
		})
	}
	return out, nil
}

func checkShares(name string, shares map[string]float64) error {
	if len(shares) == 0 {
		return fmt.Errorf("mock %s must not be empty", name)
	}
	total := 0.0
	for k, v := range shares {
		if v < 0 {
			return fmt.Errorf("mock %s[%q] is negative", name, k)
		}
		total += v
	}
	if total < 0.99 || total > 1.01 {
		return fmt.Errorf("mock %s must sum to 1, got %.4f", name, total)
	}
	return nil
}

func weightedKeys(shares map[string]float64) []string {
	keys := make([]string, 0, len(shares))
	for k := range shares {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func pick(rng *rand.Rand, keys []string, shares map[string]float64) string {
	r := rng.Float64()
	acc := 0.0
	for _, k := range keys {
		acc += shares[k]
		if r < acc {
			return k
		}
	}
	return keys[len(keys)-1]
}
