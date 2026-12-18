package main

import (
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
)

func recoverWorker(ctx context.Context, args ...string) ([]byte, error) {
	path := filepath.Join(".runtime", "executor")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(os.Environ(), "LLM_API_KEY=", "DATABASE_URL=", "OTTER_TOKEN=")
	return cmd.Output()
}
func (a *API) recovery(g *gin.RouterGroup) {
	enabled := func(c *gin.Context) {
		if os.Getenv("OTTER_K8S") != "1" {
			c.AbortWithStatus(403)
		}
	}
	g.GET("/remediations/worker", enabled, authorise, func(c *gin.Context) {
		b, err := recoverWorker(c.Request.Context())
		if err != nil {
			c.Status(503)
			return
		}
		c.Data(200, "application/json", b)
	})
	g.POST("/remediations/:id/approve", enabled, authorise, func(c *gin.Context) {
		rev := c.Param("id")
		if !regexp.MustCompile("^[0-9]{1,20}$").MatchString(rev) {
			c.Status(400)
			return
		}
		b, err := recoverWorker(c.Request.Context())
		var target struct{ Revision, Version string }
		if err != nil || json.Unmarshal(b, &target) != nil || target.Revision != rev || target.Version != "broken" {
			c.Status(409)
			return
		}
		if a.store.Audit("approval", target) != nil {
			c.Status(503)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 95*time.Second)
		defer cancel()
		_, err = recoverWorker(ctx, "approve", rev)
		success := err == nil
		if a.store.Audit("rollout", gin.H{"revision": rev, "ready": success}) != nil {
			c.Status(503)
			return
		}
		if !success {
			c.Status(409)
			return
		}
		c.JSON(200, gin.H{"rollout": "ready", "business": "pending"})
	})
}
