package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/ZoeySigel/otterops/internal/agent"
	"github.com/ZoeySigel/otterops/internal/benchmark"
	"github.com/ZoeySigel/otterops/internal/engine"
	"github.com/ZoeySigel/otterops/internal/storage"
	"github.com/gin-gonic/gin"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Case struct {
	engine.Run
	Analysis engine.Finding
	Root     string
}
type Job struct {
	Done   chan struct{}
	Report agent.Report
	Events []agent.Event
	Notify chan struct{}
}
type API struct {
	mutex sync.Mutex
	jobs  map[string]*Job
	books []agent.Book
	store storage.Store
	opts  agent.Options
	busy  bool
	state string
}

func load() ([]engine.Run, error) {
	return engine.Load("experiments/fixtures", ".runtime/runs", "experiments/heldout")
}
func analyzeCase(r engine.Run) Case {
	points := r.Points
	if r.Scenario != "" {
		points = engine.PreRepair(r)
	}
	f := engine.Analyze(points, true)
	return Case{r, f, f.Root()}
}
func find(id string) (Case, bool) {
	runs, err := load()
	if err != nil {
		return Case{}, false
	}
	for _, r := range runs {
		if r.ID == id {
			return analyzeCase(r), true
		}
	}
	return Case{}, false
}
func (a *API) start(c *gin.Context) {
	incident, ok := find(c.Param("id"))
	if !ok {
		c.Status(404)
		return
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if len(a.jobs) >= 128 {
		for k, j := range a.jobs {
			select {
			case <-j.Done:
				delete(a.jobs, k)
			default:
			}
		}
	}
	if len(a.jobs) >= 128 {
		c.Status(429)
		return
	}
	key := make([]byte, 12)
	rand.Read(key)
	id := hex.EncodeToString(key)
	j := &Job{Done: make(chan struct{}), Notify: make(chan struct{})}
	a.jobs[id] = j
	go func() {
		defer close(j.Done)
		opts := a.opts
		opts.Evidence = agent.Evidence(incident.ID, incident.Analysis.Cutoff)
		j.Report = agent.Investigate(context.Background(), opts, incident.Analysis, a.books, func(ev agent.Event) {
			a.mutex.Lock()
			defer a.mutex.Unlock()
			j.Events = append(j.Events, ev)
			close(j.Notify)
			j.Notify = make(chan struct{})
		})
		if err := a.store.Audit("investigation", gin.H{"case": incident.ID, "id": id, "report": j.Report}); err != nil {
			log.Print(err)
		}
	}()
	c.JSON(202, gin.H{"id": id})
}
func (a *API) stream(c *gin.Context) {
	a.mutex.Lock()
	j := a.jobs[c.Param("id")]
	a.mutex.Unlock()
	if j == nil {
		c.Status(404)
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	cursor := 0
	for {
		a.mutex.Lock()
		events := append([]agent.Event{}, j.Events[cursor:]...)
		notify := j.Notify
		a.mutex.Unlock()
		for _, e := range events {
			c.SSEvent("tool", e)
			cursor++
			c.Writer.Flush()
		}
		select {
		case <-c.Request.Context().Done():
			return
		case <-notify:
			continue
		case <-j.Done:
			if cursor < len(j.Report.Calls) {
				continue
			}
			c.SSEvent("report", j.Report)
			c.Writer.Flush()
			return
		}
	}
}
func authorise(c *gin.Context) {
	token := os.Getenv("OTTER_TOKEN")
	if len(token) < 16 || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+token)) != 1 {
		c.AbortWithStatus(403)
	}
}
func (a *API) experiment(c *gin.Context) {
	var input struct{ Fault string }
	if c.ShouldBindJSON(&input) != nil || !strings.Contains("|api|worker|publisher|redis|mysql|rabbitmq|healthy|burst|", "|"+input.Fault+"|") || strings.Contains(input.Fault, "|") {
		c.Status(400)
		return
	}
	if os.Getenv("OTTER_LAB") != "1" {
		c.Status(403)
		return
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.busy {
		c.Status(409)
		return
	}
	if err := a.store.Audit("experiment", input); err != nil {
		c.Status(503)
		return
	}
	a.busy = true
	a.state = "running"
	go func() {
		cmd := exec.Command("python", "scripts/lab.py", input.Fault)
		cmd.Env = append(os.Environ(), "LLM_API_KEY=", "DATABASE_URL=", "OTTER_TOKEN=")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err := cmd.Run()
		a.mutex.Lock()
		defer a.mutex.Unlock()
		a.busy = false
		a.state = "finished"
		if err != nil {
			a.state = "failed"
			log.Print(err)
		}
		a.store.Audit("experiment_result", a.state)
	}()
	c.JSON(202, gin.H{"status": "running"})
}
func (a *API) router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), func(c *gin.Context) {
		if c.Request.Host != "127.0.0.1:8790" && c.Request.Host != "localhost:8790" {
			c.AbortWithStatus(403)
			return
		}
		if c.Request.Method != "GET" && c.GetHeader("X-OtterOps") != "console" && c.GetHeader("Authorization") == "" {
			c.AbortWithStatus(403)
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
	})
	g := r.Group("/api/v1")
	a.recovery(g)
	g.GET("/benchmarks/paired", func(c *gin.Context) {
		runs, err := engine.Load("experiments/heldout")
		if err != nil {
			c.Status(500)
			return
		}
		result, err := benchmark.Compare(runs, "experiments/deepseek")
		if err != nil {
			log.Print(err)
			c.JSON(500, gin.H{"error": "evidence integrity check failed"})
			return
		}
		c.JSON(200, result)
	})
	g.GET("/incidents", func(c *gin.Context) {
		runs, err := load()
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		cases := []Case{}
		for _, run := range runs {
			cases = append(cases, analyzeCase(run))
		}
		a.mutex.Lock()
		state := a.state
		a.mutex.Unlock()
		c.JSON(200, gin.H{"cases": cases, "books": a.books, "edges": engine.Edges, "model": a.opts.Enabled(), "lab": os.Getenv("OTTER_LAB") == "1", "state": state, "scores": []engine.Score{engine.Evaluate(runs, false), engine.Evaluate(runs, true)}})
	})
	g.GET("/incidents/:id", func(c *gin.Context) {
		inc, ok := find(c.Param("id"))
		if !ok {
			c.Status(404)
			return
		}
		c.JSON(200, inc)
	})
	g.GET("/services/topology", func(c *gin.Context) { c.JSON(200, engine.Edges) })
	g.POST("/incidents/:id/investigations", a.start)
	g.GET("/investigations/:id/stream", a.stream)
	g.POST("/experiments", authorise, a.experiment)
	g.GET("/experiments/:id", func(c *gin.Context) {
		inc, ok := find(c.Param("id"))
		if !ok {
			c.Status(404)
			return
		}
		c.JSON(200, inc)
	})
	g.POST("/alerts/webhook", authorise, func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 65536)
		var payload struct {
			Alerts []struct {
				Status, Fingerprint string
				Labels              map[string]string
			}
		}
		if c.ShouldBindJSON(&payload) != nil {
			c.Status(400)
			return
		}
		if a.store.Audit("alerts", payload) != nil {
			c.Status(503)
			return
		}
		c.Status(202)
	})
	r.Static("/assets", "web/dist/assets")
	r.GET("/", func(c *gin.Context) { c.File(filepath.Join("web", "dist", "index.html")) })
	return r
}
func main() {
	if err := os.MkdirAll(".runtime", 0700); err != nil {
		log.Fatal(err)
	}
	a := API{jobs: map[string]*Job{}, opts: agent.Env()}
	raw, err := os.ReadFile("runbooks/catalog.json")
	if err != nil {
		log.Fatal(err)
	}
	if err = json.Unmarshal(raw, &a.books); err != nil {
		log.Fatal(err)
	}
	a.store, err = storage.Open(context.Background(), a.books)
	if err != nil {
		log.Fatal(err)
	}
	a.opts.Search = a.store.Search
	srv := http.Server{Addr: "127.0.0.1:8790", Handler: a.router(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	fmt.Println("OtterOps http://127.0.0.1:8790")
	log.Fatal(srv.ListenAndServe())
}
