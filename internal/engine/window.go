package engine

import "math"

// PreRepair uses the intervention timestamp only to censor observations. No
// injection label, case ID, repair result or duration enters the model input.
func PreRepair(r Run) []Point {
	end := len(r.Points)
	if r.Repair > 0 {
		for i, p := range r.Points {
			if p["t"] >= r.Repair {
				end = i
				break
			}
		}
	}
	return r.Points[:end]
}
func Window(points []Point) map[string]any {
	summary := map[string]any{}
	for _, key := range []string{"success", "qps", "apis", "p95", "mysql", "redis", "rabbitmq", "ready", "consumers", "unacked", "overdue", "outbox", "oldest"} {
		var values []float64
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range points {
			if x, ok := p[key]; ok {
				values = append(values, x)
				lo = math.Min(lo, x)
				hi = math.Max(hi, x)
			}
		}
		if len(values) == 0 {
			continue
		}
		n := min(6, len(values))
		v := []float64{median(values[:n]), median(values[len(values)-n:]), lo, hi, values[len(values)-1]}
		for i := range v {
			v[i] = math.Round(v[i]*100) / 100
		}
		summary[key] = v
	}
	return summary
}
