package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/ZoeySigel/otterops/internal/agent"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"os"
	"strings"
	"time"
)

type Store struct{ Pool *pgxpool.Pool }

func Open(ctx context.Context, books []agent.Book) (Store, error) {
	var s Store
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return s, nil
	}
	p, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return s, err
	}
	s.Pool = p
	_, err = p.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS vector;
 CREATE TABLE IF NOT EXISTS runbooks(service text primary key,body jsonb not null,embedding vector);
 CREATE TABLE IF NOT EXISTS audit(id bigserial primary key,at timestamptz default now(),kind text,payload jsonb);`)
	if err != nil {
		return s, err
	}
	for _, book := range books {
		b, _ := json.Marshal(book)
		_, err = p.Exec(ctx, "INSERT INTO runbooks(service,body,embedding) VALUES($1,$2,$3::vector) ON CONFLICT(service) DO UPDATE SET body=excluded.body,embedding=excluded.embedding", book.Service, b, embed(ctx, string(b)))
		if err != nil {
			return s, err
		}
	}
	return s, nil
}
func embed(ctx context.Context, input string) any {
	model := os.Getenv("EMBEDDING_MODEL")
	o := agent.Env()
	if model == "" || !o.Enabled() {
		return nil
	}
	data, _ := json.Marshal(map[string]string{"model": model, "input": input})
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(o.Base, "/")+"/embeddings", bytes.NewReader(data))
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+o.Key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 7 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var out struct {
		Data []struct{ Embedding []float64 }
	}
	if json.NewDecoder(res.Body).Decode(&out) != nil || len(out.Data) == 0 || len(out.Data[0].Embedding) == 0 {
		return nil
	}
	v, _ := json.Marshal(out.Data[0].Embedding)
	return string(v)
}
func (s Store) Search(ctx context.Context, q string) []agent.Book {
	if s.Pool == nil {
		return nil
	}
	rows, err := s.Pool.Query(ctx, `SELECT body FROM runbooks WHERE service=$1 OR to_tsvector('simple',body::text) @@ plainto_tsquery('simple',$1) OR ($2::vector IS NOT NULL AND embedding IS NOT NULL)
 ORDER BY (service=$1) DESC, ts_rank(to_tsvector('simple',body::text),plainto_tsquery('simple',$1)) + coalesce(1-(embedding <=> $2::vector),0) DESC LIMIT 3`, q, embed(ctx, q))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []agent.Book
	for rows.Next() {
		var b agent.Book
		if rows.Scan(&b) == nil {
			out = append(out, b)
		}
	}
	return out
}
func (s Store) Audit(kind string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if s.Pool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err = s.Pool.Exec(ctx, "INSERT INTO audit(kind,payload) VALUES($1,$2)", kind, b)
		return err
	}
	f, err := os.OpenFile(".runtime/audit.jsonl", os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "{\"at\":%d,\"kind\":%q,\"payload\":%s}\n", time.Now().Unix(), kind, b)
	return err
}
