package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ist  = time.FixedZone("IST", 5*3600+1800)
	idRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

type Tx struct {
	ID       string  `json:"id"`
	Amount   float64 `json:"amount"`
	Type     string  `json:"type"`
	Merchant string  `json:"merchant"`
	Account  string  `json:"account"`
	Time     string  `json:"time"`
	Logged   bool    `json:"logged"`
}

func records() string {
	c := os.Getenv("PB_COLLECTION")
	if c == "" {
		c = "transactions"
	}
	return "/api/collections/" + url.PathEscape(c) + "/records"
}

// fetch reads every page of records matching the filter, newest first
func fetch(ctx context.Context, filter string) ([]Tx, error) {
	out := []Tx{}
	for page := 1; ; page++ {
		q := url.Values{"filter": {filter}, "sort": {"-created"}, "perPage": {"500"}, "page": {strconv.Itoa(page)}}
		req, err := http.NewRequestWithContext(ctx, "GET", pbURL+records()+"?"+q.Encode(), nil)
		if err != nil {
			return nil, err
		}
		if t := os.Getenv("PB_TOKEN"); t != "" {
			req.Header.Set("Authorization", t)
		}
		res, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		var body struct {
			TotalPages int `json:"totalPages"`
			Items      []struct {
				ID      string  `json:"id"`
				Account string  `json:"account"`
				Value   float64 `json:"value"`
				Type    string  `json:"type"`
				Notes   string  `json:"notes"`
				Hide    bool    `json:"hide"`
				Created string  `json:"created"`
			} `json:"items"`
		}
		err = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("pocketbase returned %d", res.StatusCode)
		}
		if err != nil {
			return nil, err
		}
		for _, r := range body.Items {
			name := strings.TrimSpace(r.Notes)
			if name == "" {
				name = "Debit"
				if r.Type == "credit" {
					name = "Credit"
				}
			}
			out = append(out, Tx{r.ID, r.Value, r.Type, name, r.Account, strings.Replace(r.Created, " ", "T", 1), r.Hide})
		}
		if page >= body.TotalPages {
			return out, nil
		}
	}
}

func list(w http.ResponseWriter, r *http.Request, event, filter string) {
	txs, err := fetch(r.Context(), filter)
	if err != nil {
		auditLog("transactions", "transactions.error", "error", "failure", "Transactions query failed", "labapi", map[string]string{"event": event, "error": err.Error()})
		fail(w, 502, err)
		return
	}
	auditLog("transactions", event, "info", "success", "Transactions API executed", "labapi", map[string]int{"count": len(txs)})
	reply(w, 200, map[string]any{"transactions": txs})
}

func transactionRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /transactions/today", func(w http.ResponseWriter, r *http.Request) {
		y, mo, d := time.Now().In(ist).Date()
		start := time.Date(y, mo, d, 0, 0, 0, 0, ist).UTC()
		const f = "2006-01-02 15:04:05.000Z"
		list(w, r, "transactions.today", fmt.Sprintf("created >= '%s' && created < '%s'", start.Format(f), start.Add(24*time.Hour).Format(f)))
	})
	m.HandleFunc("GET /transactions/pending", func(w http.ResponseWriter, r *http.Request) {
		list(w, r, "transactions.pending", "hide = false")
	})
	m.HandleFunc("POST /transactions/{id}/log", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !idRe.MatchString(id) {
			reply(w, 400, map[string]string{"error": "bad id"})
			return
		}
		auditLog("transactions", "transactions.log", "info", "success", "Transaction marked as logged", "labapi", map[string]string{"id": id})
		pb(w, r, "PATCH", records()+"/"+id, strings.NewReader(`{"hide":true}`))
	})
}
