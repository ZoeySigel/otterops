// Package benchmark evaluates paired trials offline, without model credentials.
package benchmark

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/ZoeySigel/otterops/internal/agent"
	"github.com/ZoeySigel/otterops/internal/engine"
)

type Archive struct {
	ID, Group, Model, Digest string
	Cutoff                   float64
	Report                   agent.Report
}

type Prediction struct {
	Root                          string
	Millis, Input, Cached, Output int64
	Requests                      int
	Cost                          float64
	Valid                         bool
	Answer                        agent.Answer
}
type Pair struct {
	ID, Truth, Scenario, Digest string
	Cutoff                      float64
	Writes, Mismatch            int
	Verify                      float64
	Prediction                  map[string]Prediction
}
type Group struct {
	Correct, FaultHits, ControlHits, FalsePositives, Abstained, Invalid, Requests int
	Input, Cached, Output                                                         int64
	P50ms, P95ms                                                                  int64
	Cost                                                                          float64
}
type Comparison struct {
	Pairs                                                                              []Pair
	Groups                                                                             map[string]*Group
	Faults, Controls, Both, OnlyC, OnlyD, Neither, Pending, Writes, Mismatch, Verified int
	Model                                                                              string
}

// CNY at the published off-peak Flash rate on the experiment date. Prices
// are deliberately kept separate from the more conservative API guard.
func Cost(input, cached, output int64) float64 {
	return (float64(input-cached) + .02*float64(cached) + 4*float64(output)) / 1e6
}

func validate(a Archive, r engine.Run, group string, f engine.Finding, window map[string]any, digest string) (Prediction, error) {
	if a.ID != r.ID || a.Group != group || a.Cutoff != f.Cutoff || a.Digest != digest || a.Model != "deepseek-flash" {
		return Prediction{}, fmt.Errorf("%s/%s mismatched observation window or model", r.ID, group)
	}
	p := Prediction{Root: a.Report.Answer.Root, Answer: a.Report.Answer, Millis: a.Report.Millis, Valid: a.Report.Mode == "model"}
	if !p.Valid {
		p.Root = "unknown"
	}
	seen := false
	for _, event := range a.Report.Calls {
		if event.Tool == "query_metrics" {
			if !sameJSON(event.Data, f.Snapshot) {
				return p, errors.New("unexpected metrics snapshot")
			}
			continue
		}
		if event.Tool != "inspect_window" {
			return p, errors.New("unexpected investigation tool")
		}
		observed := event.Data
		if group == "D" {
			data, ok := observed.(map[string]any)
			if !ok {
				return p, errors.New("missing enhanced observations")
			}
			if !sameJSON(data["dependencies"], engine.Edges) || !sameJSON(data["candidates"], f.Ranking) || !sameJSON(data["signals"], f.Signals) {
				return p, errors.New("unexpected topology or detector evidence")
			}
			book, ok := data["reference"].(map[string]any)
			if !ok || book["service"] != f.Root() {
				return p, errors.New("runbook does not match detector")
			}
			observed = data["observations"]
		}
		raw, _ := json.Marshal(observed)
		expected, _ := json.Marshal(window)
		if string(raw) != string(expected) {
			return p, errors.New("archived observation does not match raw samples")
		}
		seen = true
	}
	if p.Valid && (!seen || !slices.Contains(p.Answer.Citations, "inspect_window")) {
		return p, errors.New("missing tool evidence")
	}
	for _, u := range a.Report.Usage {
		if u.Input < u.Cached || u.Cached < 0 || u.Output < 0 || u.Total != u.Input+u.Output || u.Model != a.Model {
			return p, errors.New("invalid token receipt")
		}
		p.Input += u.Input
		p.Output += u.Output
		p.Cached += u.Cached
		p.Requests++
	}
	if p.Input+p.Output != a.Report.Tokens || p.Valid && p.Requests == 0 {
		return p, errors.New("invalid usage total")
	}
	p.Cost = Cost(p.Input, p.Cached, p.Output)
	return p, nil
}
func sameJSON(actual, expected any) bool {
	b, err := json.Marshal(expected)
	if err != nil {
		return false
	}
	var normalized any
	if json.Unmarshal(b, &normalized) != nil {
		return false
	}
	a, err := json.Marshal(actual)
	b, _ = json.Marshal(normalized)
	return err == nil && string(a) == string(b)
}
func score(g *Group, p Prediction, truth string) bool {
	g.Input += p.Input
	g.Output += p.Output
	g.Cached += p.Cached
	g.Requests += p.Requests
	g.Cost += p.Cost
	if !p.Valid {
		g.Invalid++
		return false
	}
	if p.Root == "unknown" {
		g.Abstained++
		return false
	}
	if p.Root != truth {
		if truth == "healthy" {
			g.FalsePositives++
		}
		return false
	}
	g.Correct++
	if truth == "healthy" {
		g.ControlHits++
	} else {
		g.FaultHits++
	}
	return true
}
func Compare(runs []engine.Run, dir string) (Comparison, error) {
	c := Comparison{Groups: map[string]*Group{"A": {}, "B": {}, "C": {}, "D": {}}, Pairs: []Pair{}, Model: "deepseek-flash"}
	times := map[string][]int64{}
	for _, run := range runs {
		if run.Mismatch < 0 || run.Repair <= run.Onset {
			c.Pending++
			continue
		}
		before := engine.PreRepair(run)
		f := engine.Analyze(before, true)
		if len(before) == 0 {
			return c, errors.New("empty trial")
		}
		for len(before) > 0 && before[len(before)-1]["t"] > f.Cutoff {
			before = before[:len(before)-1]
		}
		window := engine.Window(before)
		b, _ := json.Marshal(window)
		digest := fmt.Sprintf("%x", sha256.Sum256(b))
		row := Pair{ID: run.ID, Truth: run.Truth, Scenario: run.Scenario, Digest: digest, Cutoff: f.Cutoff, Writes: run.Writes, Mismatch: run.Mismatch, Verify: run.Verify, Prediction: map[string]Prediction{}}
		for _, name := range []string{"A", "B"} {
			row.Prediction[name] = Prediction{Root: engine.Analyze(before, name == "B").Root(), Valid: true}
		}
		for _, group := range []string{"C", "D"} {
			raw, err := os.ReadFile(filepath.Join(dir, run.ID+"-"+group+".json"))
			if os.IsNotExist(err) {
				break
			}
			if err != nil {
				return c, err
			}
			var a Archive
			if err = json.Unmarshal(raw, &a); err != nil {
				return c, err
			}
			p, err := validate(a, run, group, f, window, digest)
			if err != nil {
				return c, fmt.Errorf("%s/%s: %w", run.ID, group, err)
			}
			row.Prediction[group] = p
		}
		if len(row.Prediction) != 4 {
			c.Pending++
			continue
		}
		if run.Truth == "healthy" {
			c.Controls++
		} else {
			c.Faults++
		}
		ok := map[string]bool{}
		for name, p := range row.Prediction {
			ok[name] = score(c.Groups[name], p, row.Truth)
			times[name] = append(times[name], p.Millis)
		}
		switch {
		case ok["C"] && ok["D"]:
			c.Both++
		case ok["C"]:
			c.OnlyC++
		case ok["D"]:
			c.OnlyD++
		default:
			c.Neither++
		}
		c.Writes += run.Writes
		c.Mismatch += run.Mismatch
		if run.Verify > 0 && run.Mismatch == 0 && run.Writes > 0 {
			c.Verified++
		}
		c.Pairs = append(c.Pairs, row)
	}
	for name, v := range times {
		slices.Sort(v)
		c.Groups[name].P50ms = v[(len(v)-1)/2]
		c.Groups[name].P95ms = v[int(math.Ceil(.95*float64(len(v))))-1]
	}
	sort.Slice(c.Pairs, func(i, j int) bool { return c.Pairs[i].ID < c.Pairs[j].ID })
	return c, nil
}
