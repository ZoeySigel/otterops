package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

func Load(dirs ...string) ([]Run, error) {
	var out []Run
	seen := map[string]bool{}
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			b, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			var r Run
			if err = json.Unmarshal(b, &r); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			if r.ID == "" || len(r.Points) == 0 {
				return nil, fmt.Errorf("invalid run %s", file)
			}
			if !seen[r.ID] {
				out = append(out, r)
				seen[r.ID] = true
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, nil
}

type Score struct {
	N, Detected, Top1, Top3, Controls, FalsePositives, Raw, Incidents int
	Median                                                            float64
}

func Evaluate(runs []Run, dynamic bool) Score {
	var b Score
	var delays []float64
	for _, r := range runs {
		if r.Mismatch < 0 {
			continue
		}
		points := r.Points
		if r.Scenario != "" {
			points = PreRepair(r)
		}
		f := Analyze(points, dynamic)
		b.Raw += f.Raw
		if f.At > 0 {
			b.Incidents++
		}
		if r.Truth == "healthy" {
			b.Controls++
			if f.At > 0 {
				b.FalsePositives++
			}
			continue
		}
		b.N++
		if f.At == 0 || f.At < r.Onset || f.At > r.Repair {
			continue
		}
		b.Detected++
		delays = append(delays, f.At-r.Onset)
		if f.Root() == r.Truth {
			b.Top1++
		}
		for _, c := range f.Ranking {
			if c.Service == r.Truth {
				b.Top3++
				break
			}
		}
	}
	if len(delays) > 0 {
		b.Median = median(delays)
	}
	return b
}
