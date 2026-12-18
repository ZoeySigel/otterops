package main

import (
	"github.com/ZoeySigel/otterops/internal/agent"
	"os"
	"testing"
)

func TestBudgetReservation(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir(".runtime", 0700); err != nil {
		t.Fatal(err)
	}
	b := new(budget)
	settle, err := b.reserve(300, 320)
	if err != nil {
		t.Fatal(err)
	}
	if b.spent != 7256 {
		t.Fatalf("missing pending reservation %d", b.spent)
	}
	settle(agent.Usage{Input: 200, Cached: 128, Output: 25})
	data, err := os.ReadFile(ledger)
	if err != nil || string(data) != "600" {
		t.Fatalf("ledger %s: %v", data, err)
	}
	if _, err = b.reserve(capMicro, 320); err == nil || b.spent != 600 {
		t.Fatal("budget bypass")
	}
}
