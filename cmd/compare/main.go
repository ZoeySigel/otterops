package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ZoeySigel/otterops/internal/benchmark"
	"github.com/ZoeySigel/otterops/internal/engine"
	"log"
	"os"
)

func main() {
	strict := flag.Bool("strict", false, "require the full 80-trial paired cohort")
	repeat := flag.Bool("repeat", false, "evaluate privately re-run model responses")
	fresh := flag.Bool("fresh", false, "evaluate private responses against new local trials")
	flag.Parse()
	source, answers := "experiments/heldout", "experiments/deepseek"
	if *repeat || *fresh {
		answers = ".runtime/repeat/deepseek"
	}
	if *fresh {
		source = ".runtime/repeat/heldout"
	}
	runs, err := engine.Load(source)
	if err != nil {
		log.Fatal(err)
	}
	report, err := benchmark.Compare(runs, answers)
	if err != nil {
		log.Fatal(err)
	}
	if *strict {
		if len(report.Pairs) != 80 || report.Pending != 0 || report.Faults != 60 || report.Controls != 20 {
			log.Fatal("incomplete cohort")
		}
		counts := map[string]int{}
		for i, r := range report.Pairs {
			expected := r.Scenario
			if expected == "burst" {
				expected = "healthy"
			}
			if r.ID != fmt.Sprintf("OO-%03d", i+1) || r.Truth != expected {
				log.Fatal("unexpected trial identity or label: ", r.ID)
			}
			counts[r.Scenario]++
			if i%8 == 7 {
				for _, n := range counts {
					if n != (i+1)/8 {
						log.Fatal("unbalanced trial block: ", r.ID)
					}
				}
			}
		}
		for _, s := range []string{"api", "worker", "publisher", "redis", "mysql", "rabbitmq", "healthy", "burst"} {
			if counts[s] != 10 {
				log.Fatal("unbalanced cohort: ", s)
			}
		}
	}
	enc := json.NewEncoder(os.Stdout)
	if err = enc.Encode(report); err != nil {
		log.Fatal(err)
	}
}
