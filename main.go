package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	db    *pgxpool.Pool
	pbURL = strings.TrimRight(os.Getenv("PB_URL"), "/")
	hc    = &http.Client{Timeout: 10 * time.Second}
)

func must(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("missing env %s", k)
	}
	return v
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// fail logs the real error and hides it from the caller
func fail(w http.ResponseWriter, code int, err error) {
	log.Println(err)
	reply(w, code, map[string]string{"error": http.StatusText(code)})
}

// pb forwards one request to PocketBase and relays the answer
func pb(w http.ResponseWriter, r *http.Request, method, path string, body io.Reader) {
	req, err := http.NewRequestWithContext(r.Context(), method, pbURL+path, body)
	if err != nil {
		fail(w, 500, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if t := os.Getenv("PB_TOKEN"); t != "" {
		req.Header.Set("Authorization", t)
	}
	res, err := hc.Do(req)
	if err != nil {
		fail(w, 502, err)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}

func main() {
	key := must("API_KEY")
	must("PB_URL")
	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(must("PGUSER"), must("PGPASSWORD")),
		Host:   net.JoinHostPort(must("PGHOST"), must("PGPORT")),
		Path:   "/" + must("PGDATABASE"),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var err error
	if db, err = pgxpool.New(ctx, dsn.String()); err != nil {
		log.Fatal(err)
	}
	if _, err = db.Exec(ctx, schema); err != nil {
		log.Fatal(err)
	}

	api := http.NewServeMux()
	routes(api)

	root := http.NewServeMux()
	root.HandleFunc("GET /health", health) // no key needed
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) != 1 {
			reply(w, 401, map[string]string{"error": "Unauthorized"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		api.ServeHTTP(w, r)
	})

	s := &http.Server{Addr: ":8080", Handler: root, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second}
	log.Println("listening on :8080")
	log.Fatal(s.ListenAndServe())
}
