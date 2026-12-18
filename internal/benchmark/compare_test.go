package benchmark

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/ZoeySigel/otterops/internal/engine"
)

func TestCostAndScoring(t *testing.T) {
	if math.Abs(Cost(2e6, 1e6, 1e6)-5.02) > 1e-10 {
		t.Fatal("cache was double billed")
	}
	g := new(Group)
	for _, p := range []Prediction{{Root: "healthy"}, {Root: "unknown", Valid: true}, {Root: "api", Valid: true}} {
		if score(g, p, "healthy") {
			t.Fatal("incorrect credit")
		}
	}
	if g.Invalid != 1 || g.Abstained != 1 || g.FalsePositives != 1 {
		t.Fatal(g)
	}
}

func TestObservationBoundary(t *testing.T) {
	root := "../../experiments"
	runs, err := engine.Load(root + "/heldout")
	if err != nil {
		t.Fatal(err)
	}
	var r engine.Run
	for _, x := range runs {
		if x.ID == "OO-004" {
			r = x
		}
	}
	dir := root + "/deepseek"
	paired := func(path string) (Comparison, error) { return Compare([]engine.Run{r}, path) }
	c, err := paired(dir)
	if err != nil || len(c.Pairs) != 1 || c.OnlyD != 1 {
		t.Fatalf("unexpected paired result: %v", err)
	}
	r.Points = append(engine.PreRepair(r), engine.Point{"t": r.Repair, "apis": 999})
	r.Truth = "worker"
	if after, err := paired(dir); err != nil || after.Pairs[0].Digest != c.Pairs[0].Digest || after.Neither != 1 {
		t.Fatalf("label or recovery leaked: %v", err)
	}
	tmp := t.TempDir()
	file := "OO-004-C.json"
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"tokens", "window", "digest", "citation"} {
		var a Archive
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		switch kind {
		case "tokens":
			a.Report.Usage[0].Cached = 1e8
		case "window":
			a.Report.Calls[len(a.Report.Calls)-1].Data = nil
		case "digest":
			a.Digest = "other"
		case "citation":
			a.Report.Answer.Citations = nil
		}
		changed, _ := json.Marshal(a)
		if err := os.WriteFile(filepath.Join(tmp, file), changed, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := paired(tmp); err == nil {
			t.Fatalf("accepted tampered %s", kind)
		}
	}
	r.Points[0]["apis"] = 99
	if _, err := paired(dir); err == nil {
		t.Fatal("accepted changed raw samples")
	}
}
