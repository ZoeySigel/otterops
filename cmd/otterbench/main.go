package main

import (
	"context"
	"encoding/json"
	"github.com/ZoeySigel/otterops/internal/agent"
	"github.com/ZoeySigel/otterops/internal/engine"
	"log"
	"os"
)

func main() {
	dirs := os.Args[1:]
	if len(dirs) == 0 {
		dirs = []string{"experiments/fixtures", ".runtime/runs"}
	}
	runs, err := engine.Load(dirs...)
	if err != nil {
		log.Fatal(err)
	}
	enc := json.NewEncoder(os.Stdout)
	var books []agent.Book
	options := agent.Env()
	models := os.Getenv("BENCH_MODELS") == "1"
	if models {
		if options.Model == "deepseek-flash" {
			log.Fatal("Use scripts/deepbench.py for budgeted DeepSeek evaluation")
		}
		if !options.Enabled() {
			log.Fatal("model credentials required for C/D")
		}
		raw, err := os.ReadFile("runbooks/catalog.json")
		if err != nil {
			log.Fatal(err)
		}
		if err = json.Unmarshal(raw, &books); err != nil {
			log.Fatal(err)
		}
	}
	for _, r := range runs {
		points := r.Points
		if r.Scenario != "" {
			points = engine.PreRepair(r)
		}
		f := engine.Analyze(points, true)
		enc.Encode([]any{r.ID, r.Truth, f.Root(), f.At, f.Signals})
		if models && r.Mismatch >= 0 {
			options.Evidence = agent.Evidence(r.ID, f.Cutoff)
			for _, group := range []string{"C", "D"} {
				options.Raw = group == "C"
				res := agent.Investigate(context.Background(), options, f, books, func(agent.Event) {})
				enc.Encode(map[string]any{"case": r.ID, "group": group, "correct": res.Mode == "model" && res.Answer.Root == r.Truth, "report": res})
			}
		}
	}
	enc.Encode(map[string]engine.Score{"A": engine.Evaluate(runs, false), "B": engine.Evaluate(runs, true)})
}
