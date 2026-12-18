// Package engine receives observations only. Experiment labels are never passed to Analyze.
package engine

import (
	"fmt"
	"math"
	"sort"
)

type Point map[string]float64
type Run struct {
	ID       string  `json:"id"`
	Origin   string  `json:"origin"`
	Start    int64   `json:"start"`
	Truth    string  `json:"truth"`
	Scenario string  `json:"scenario,omitempty"`
	Onset    float64 `json:"onset"`
	Repair   float64 `json:"repair"`
	Verify   float64 `json:"verify"`
	Writes   int     `json:"writes"`
	Mismatch int     `json:"mismatch"`
	Points   []Point `json:"points"`
}
type Signal struct {
	Key, Service, Method string
	At, Value, Bound     float64
}
type Candidate struct {
	Service  string
	Score    int
	Evidence []string
}
type Finding struct {
	At, Cutoff float64
	Signals    []Signal
	Ranking    []Candidate
	Raw        int
	Missing    bool
	Snapshot   Point
}

var Edges = [][2]string{{"api", "outbox"}, {"outbox", "publisher"}, {"publisher", "rabbitmq"}, {"rabbitmq", "worker"}, {"worker", "storage"}, {"mysql", "outbox"}, {"mysql", "storage"}, {"redis", "api"}}

type metric struct {
	key, node        string
	threshold, scale float64
	low              bool
}

var metrics = []metric{
	{"consumers", "worker", 1, 1, true}, {"ready", "worker", 10, 5, false}, {"outbox", "publisher", 10, 5, false},
	{"apis", "api", 2, 1, true}, {"redis", "redis", 65, 12, false}, {"mysql", "mysql", 65, 12, false}, {"rabbitmq", "rabbitmq", 65, 12, false},
	{"overdue", "storage", 0, 1, false}, {"p95", "api", 350, 50, false}, {"success", "api", 98, 2, true},
}

func median(v []float64) float64 {
	x := append([]float64{}, v...)
	sort.Float64s(x)
	return (x[len(x)/2] + x[(len(x)-1)/2]) / 2
}

type tracker struct {
	history            []float64
	ewma, cusum, first float64
	count              int
}

func (s *tracker) observe(m metric, v, t float64, dynamic bool) (Signal, bool) {
	sign := 1.
	if m.low {
		sign = -1
	}
	method := ""
	limit := m.threshold
	if (v-limit)*sign > 0 {
		method = "SLO"
	}
	if dynamic && len(s.history) >= 12 && method == "" {
		med := median(s.history)
		dev := make([]float64, len(s.history))
		for i, h := range s.history {
			dev[i] = math.Abs(h - med)
		}
		sigma := math.Max(m.scale, 1.4826*median(dev))
		z := (v - med) * sign / sigma
		s.ewma = .3*z + .7*s.ewma
		s.cusum = math.Max(0, s.cusum+z-1)
		if z > 5 {
			method = "MAD"
			limit = med + sign*5*sigma
		} else if s.ewma > 2 && s.cusum > 8 {
			method = "EWMA/CUSUM"
			limit = med + sign*2*sigma
		}
	}
	if method == "" {
		s.count = 0
		s.history = append(s.history, v)
		if len(s.history) > 120 {
			s.history = s.history[1:]
		}
		return Signal{}, false
	}
	if s.count == 0 {
		s.first = t
	}
	s.count++
	return Signal{m.key, m.node, method, s.first, v, limit}, s.count >= 3
}

// Stream a single bounded incident window. Do not use repair times or future samples.
func Analyze(points []Point, dynamic bool) Finding {
	f := Finding{Missing: true}
	states := map[string]*tracker{}
	seen := map[string]int{}
	var last float64
	for _, p := range points {
		t := p["t"]
		if f.At > 0 && t > f.At+10 {
			break
		}
		f.Cutoff = t
		f.Snapshot = p
		f.Missing = false
		for _, m := range metrics {
			st := states[m.key]
			if st == nil {
				st = &tracker{}
				states[m.key] = st
			}
			v, ok := p[m.key]
			if !ok || t-last > 7 {
				st.count = 0
			}
			if !ok {
				if m.key == "ready" || m.key == "outbox" || m.key == "apis" || m.key == "consumers" {
					f.Missing = true
				}
				continue
			}
			signal, alert := st.observe(m, v, t, dynamic)
			if !alert {
				continue
			}
			if f.At == 0 {
				f.At = t
			}
			f.Raw++
			if idx, ok := seen[m.key]; ok {
				old := &f.Signals[idx]
				if math.Abs(signal.Value-signal.Bound) > math.Abs(old.Value-old.Bound) {
					old.Value = signal.Value
				}
				continue
			}
			seen[m.key] = len(f.Signals)
			f.Signals = append(f.Signals, signal)
		}
		last = t
	}
	if len(f.Signals) > 0 {
		f.Ranking = rank(f, dynamic)
	}
	return f
}
func reach(node string) map[string]bool {
	seen := map[string]bool{node: true}
	queue := []string{node}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, e := range Edges {
			if e[0] == n && !seen[e[1]] {
				seen[e[1]] = true
				queue = append(queue, e[1])
			}
		}
	}
	return seen
}
func rank(f Finding, dynamic bool) []Candidate {
	var result []Candidate
	for _, service := range []string{"api", "worker", "publisher", "redis", "mysql", "rabbitmq"} {
		nodes := reach(service)
		c := Candidate{Service: service}
		var severity, early, coverage float64
		for _, s := range f.Signals {
			if nodes[s.Service] {
				coverage++
			}
			if s.Service != service {
				continue
			}
			c.Evidence = append(c.Evidence, s.Key)
			early = math.Max(early, 1/(1+math.Max(0, s.At-f.Signals[0].At)/10))
			strength := 1.
			switch s.Key {
			case "success", "p95":
				strength = .22
			case "ready", "outbox":
				strength = .8
			case "apis", "consumers":
				strength = .85
			}
			severity = math.Max(severity, strength)
		}
		if severity == 0 {
			continue
		}
		score := severity
		if dynamic {
			score = (.25*early + .25*coverage/float64(len(f.Signals)) + .20*severity) / .70
			// Dependency probes distinguish connection failures from secondary process exits.
			if (service == "mysql" || service == "redis" || service == "rabbitmq") && severity == 1 {
				score = 1
			}
		}
		c.Score = int(math.Round(100 * score))
		result = append(result, c)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Score > result[j].Score })
	if len(result) > 3 {
		return result[:3]
	}
	return result
}
func (f Finding) Root() string {
	if len(f.Ranking) > 0 {
		return f.Ranking[0].Service
	}
	if f.Missing || f.At > 0 {
		return "unknown"
	}
	return "healthy"
}
func (f Finding) Citation(s Signal) string {
	return fmt.Sprintf("%s @ +%.1fs (%s)", s.Key, s.At, s.Method)
}
