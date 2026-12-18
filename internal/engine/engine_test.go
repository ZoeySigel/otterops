package engine

import (
	"math/rand"
	"testing"
)

func TestArchived(t *testing.T) {
	runs, err := Load("../../experiments/fixtures")
	if err != nil || len(runs) < 4 {
		t.Fatal(err)
	}
	for _, r := range runs {
		f := Analyze(r.Points, true)
		if f.Root() != r.Truth {
			t.Errorf("%s got %s", r.ID, f.Root())
		}
		if r.Truth != "healthy" && (f.At < r.Onset || f.At > r.Repair) {
			t.Errorf("%s invalid detection time %f", r.ID, f.At)
		}
		for _, p := range r.Points {
			if p["t"] > f.Cutoff {
				p["consumers"] = float64(rand.Intn(3))
				p["ready"] = 1e6
			}
		}
		if Analyze(r.Points, true).Root() != f.Root() {
			t.Error("future leakage")
		}
	}
}
func TestGap(t *testing.T) {
	if Analyze([]Point{{"t": 1, "ready": 90}, {"t": 2, "ready": 90}, {"t": 3}, {"t": 4, "ready": 90}}, true).Root() != "unknown" {
		t.Fatal("gap counted as consecutive evidence")
	}
}
func TestDeviation(t *testing.T) {
	var points []Point
	for i := 1; i <= 18; i++ {
		p := Point{"t": float64(i), "p95": 4, "apis": 2, "ready": 0, "outbox": 0, "consumers": 1}
		if i >= 14 {
			p["p95"] = 290
		}
		points = append(points, p)
	}
	if Analyze(points, false).At != 0 || Analyze(points, true).At != 16 {
		t.Fatal("MAD baseline")
	}
}
func TestBrokerOverSecondarySymptoms(t *testing.T) {
	points := []Point{}
	for i := 1; i < 9; i++ {
		points = append(points, Point{"t": float64(i), "apis": 0, "rabbitmq": 900, "consumers": 0, "outbox": 60})
	}
	f := Analyze(points, true)
	if f.Root() != "rabbitmq" || len(f.Ranking) != 3 || f.Raw <= len(f.Signals) {
		t.Fatalf("%+v", f)
	}
}
