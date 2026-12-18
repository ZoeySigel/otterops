// Budget-limited, resumable C/D evaluation. No shell, redirects or third-party endpoints.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/ZoeySigel/otterops/internal/agent"
	"github.com/ZoeySigel/otterops/internal/engine"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const endpoint = "https://api.deepseek.com"
const model = "deepseek-flash"
const capMicro = 3500000
const ledger = ".runtime/deepbench.micro"

// New evaluations are written only to the private working directory.
const dir = ".runtime/repeat/deepseek"

type budget struct {
	sync.Mutex
	spent int64
}

func (b *budget) save() error {
	if err := os.WriteFile(ledger+".tmp", []byte(strconv.FormatInt(b.spent, 10)), 0600); err != nil {
		return err
	}
	return os.Rename(ledger+".tmp", ledger)
}

// Reserve at peak prices using a byte bound plus a template allowance.
// Keep the full reservation if the response or usage receipt is lost.
func (b *budget) reserve(bytes, limit int) (func(agent.Usage), error) {
	b.Lock()
	defer b.Unlock()
	hold := int64((bytes+2048)*2 + limit*8)
	if hold+b.spent > capMicro {
		return nil, errors.New("budget exhausted")
	}
	b.spent += hold
	if err := b.save(); err != nil {
		return nil, err
	}
	return func(u agent.Usage) {
		b.Lock()
		defer b.Unlock()
		b.spent += 2*u.Input + 8*u.Output - hold
		if err := b.save(); err != nil {
			log.Fatal(err)
		}
	}, nil
}
func balance(key string) (float64, error) {
	req, _ := http.NewRequest("GET", endpoint+"/user/balance", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	c := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	var out struct {
		Info []struct {
			Currency string
			Amount   string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	if res.StatusCode == 200 && json.NewDecoder(res.Body).Decode(&out) == nil {
		for _, v := range out.Info {
			if v.Currency == "CNY" {
				return strconv.ParseFloat(v.Amount, 64)
			}
		}
	}
	return 0, fmt.Errorf("balance HTTP %d", res.StatusCode)
}
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

type record struct {
	ID, Group, Model, Digest string
	Cutoff                   float64
	Report                   agent.Report
}

func main() {
	count := flag.Int("count", 80, "number of held-out files to await")
	fresh := flag.Bool("fresh", false, "use new local trials in .runtime/repeat/heldout")
	flag.Parse()
	if *count < 1 || *count > 80 {
		log.Fatal("count out of range")
	}
	check(os.MkdirAll(dir, 0755))
	check(os.MkdirAll(".runtime", 0700))
	lock, err := os.OpenFile(".runtime/deepbench.lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		log.Fatal("another evaluation holds the budget lock")
	}
	lock.Close()
	defer os.Remove(".runtime/deepbench.lock")
	source := "experiments/heldout"
	if *fresh {
		source = ".runtime/repeat/heldout"
	}
	if err = run(*count, source); err != nil {
		fmt.Println("Stopped:", err)
		os.Remove(".runtime/deepbench.lock")
		os.Exit(1)
	}
}
func run(count int, source string) error {
	b := new(budget)
	if raw, err := os.ReadFile(ledger); err == nil {
		b.spent, err = strconv.ParseInt(string(raw), 10, 64)
		if err != nil || b.spent < 0 {
			return errors.New("invalid budget file")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	key, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return errors.New("use scripts/deepbench.py for secure input")
	}
	key = strings.TrimSpace(key)
	amount, err := balance(key)
	if err != nil {
		return err
	}
	if amount < 3.60 {
		return errors.New("low balance")
	}
	fmt.Printf("balance before %.6f CNY\n", amount)
	defer func() {
		if v, err := balance(key); err == nil {
			fmt.Printf("balance after %.6f CNY, account delta %.6f\n", v, amount-v)
		}
	}()
	var books []agent.Book
	data, err := os.ReadFile("runbooks/catalog.json")
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &books); err != nil {
		return err
	}
	opts := agent.Options{Model: model, Base: endpoint, Key: key, Reserve: b.reserve}
	for i := 1; i <= count; i++ {
		id := fmt.Sprintf("OO-%03d", i)
		path := filepath.Join(source, id+".json")
		var r engine.Run
		timeout := time.Now().Add(6 * time.Minute)
		for {
			raw, err := os.ReadFile(path)
			if err == nil && json.Unmarshal(raw, &r) == nil && r.ID == id && r.Mismatch >= 0 && r.Repair > 0 {
				break
			}
			if time.Now().After(timeout) {
				return fmt.Errorf("timed out awaiting %s", id)
			}
			time.Sleep(2 * time.Second)
		}
		points := engine.PreRepair(r)
		if len(points) < 3 {
			return errors.New("incomplete observations")
		}
		f := engine.Analyze(points, true)
		for len(points) > 0 && points[len(points)-1]["t"] > f.Cutoff {
			points = points[:len(points)-1]
		}
		opts.Window = engine.Window(points)
		raw, _ := json.Marshal(opts.Window)
		digest := fmt.Sprintf("%x", sha256.Sum256(raw))
		groups := []string{"C", "D"}
		if i%2 == 0 {
			groups[0], groups[1] = groups[1], groups[0]
		}
		// Finish checking existing pairs before launching any paid request.
		var missing []string
		for _, group := range groups {
			file := filepath.Join(dir, id+"-"+group+".json")
			raw, err := os.ReadFile(file)
			if os.IsNotExist(err) {
				missing = append(missing, group)
				continue
			}
			if err != nil {
				return err
			}
			var old record
			if json.Unmarshal(raw, &old) != nil || old.Digest != digest || old.Model != model || old.Group != group || old.ID != id || old.Cutoff != f.Cutoff {
				return fmt.Errorf("stale result %s", file)
			}
		}
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for _, group := range missing {
			file := filepath.Join(dir, id+"-"+group+".json")
			wg.Add(1)
			go func(o agent.Options) {
				defer wg.Done()
				o.Raw = group == "C"
				rep := agent.Investigate(context.Background(), o, f, books, func(agent.Event) {})
				if rep.Mode != "model" {
					rep.Answer = agent.Answer{Root: "unknown"}
					if len(rep.Usage) == 0 || strings.Contains(rep.Error, "HTTP") || strings.Contains(rep.Error, "transport") || strings.Contains(rep.Error, "budget") {
						errs <- fmt.Errorf("%s %s provider error: %s", id, group, rep.Error)
						return
					}
				}
				entry := record{id, group, model, digest, f.Cutoff, rep}
				encoded, err := json.MarshalIndent(entry, "", "  ")
				if err != nil || strings.Contains(string(encoded), key) {
					errs <- errors.New("unsafe report")
					return
				}
				if err = os.WriteFile(file+".tmp", encoded, 0600); err == nil {
					err = os.Rename(file+".tmp", file)
				}
				if err != nil {
					errs <- err
					return
				}
				fmt.Printf("%s %s %s %s %d tokens %d ms\n", id, group, rep.Mode, rep.Answer.Root, rep.Tokens, rep.Millis)
			}(opts)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			return err
		}
		fmt.Printf("%s cumulative peak allowance used %.6f CNY\n", id, float64(b.spent)/1e6)
		if i == 1 || i%10 == 0 {
			v, err := balance(key)
			if err != nil {
				return err
			}
			if amount-v > 3.40 || v < 1.5 {
				return errors.New("balance protection")
			}
		}
	}
	return nil
}
