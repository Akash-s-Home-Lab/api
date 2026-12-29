package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Edit this file to add your own logic.

const schema = `CREATE TABLE IF NOT EXISTS labapi_notes (
	id BIGSERIAL PRIMARY KEY,
	text TEXT NOT NULL,
	created TIMESTAMPTZ NOT NULL DEFAULT now())`

type Note struct {
	ID      int64     `json:"id"`
	Text    string    `json:"text"`
	Created time.Time `json:"created"`
}

func routes(m *http.ServeMux) {
	transactionRoutes(m)
	tapoRoutes(m)
	discordRoutes(m)
	auditRoutes(m)

	// Postgres
	m.HandleFunc("GET /notes", listNotes)
	m.HandleFunc("POST /notes", addNote)

	// PocketBase (expects a collection named "notes" with a "text" field)
	m.HandleFunc("GET /pb/notes", func(w http.ResponseWriter, r *http.Request) {
		pb(w, r, "GET", "/api/collections/notes/records?perPage=50", nil)
	})
	m.HandleFunc("POST /pb/notes", func(w http.ResponseWriter, r *http.Request) {
		if text, ok := readText(w, r); ok {
			b, _ := json.Marshal(map[string]string{"text": text})
			pb(w, r, "POST", "/api/collections/notes/records", bytes.NewReader(b))
		}
	})

	// PocketBase (expects a collection named "sleep" with fell_asleep_at, woke_up_at, type, quality, natural)
	m.HandleFunc("GET /pb/sleep", func(w http.ResponseWriter, r *http.Request) {
		pb(w, r, "GET", "/api/collections/sleep/records?perPage=50", nil)
	})
	m.HandleFunc("POST /pb/sleep", func(w http.ResponseWriter, r *http.Request) {
		if s, ok := readSleep(w, r); ok {
			b, _ := json.Marshal(s)
			pb(w, r, "POST", "/api/collections/sleep/records", bytes.NewReader(b))
		}
	})
}

type SleepRecord struct {
	FellAsleepAt string  `json:"fell_asleep_at"`
	WokeUpAt     string  `json:"woke_up_at"`
	Type         string  `json:"type"`
	Quality      float64 `json:"quality"`
	Natural      bool    `json:"natural"`
}

func readSleep(w http.ResponseWriter, r *http.Request) (SleepRecord, bool) {
	var in struct {
		FellAsleepAt string   `json:"fell_asleep_at"`
		WokeUpAt     string   `json:"woke_up_at"`
		Type         string   `json:"type"`
		Quality      *float64 `json:"quality"`
		Natural      *bool    `json:"natural"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		reply(w, 400, map[string]string{"error": "invalid json"})
		return SleepRecord{}, false
	}
	fellAsleep, err := time.Parse(time.RFC3339, strings.TrimSpace(in.FellAsleepAt))
	if err != nil {
		reply(w, 400, map[string]string{"error": "fell_asleep_at must be a valid RFC3339 datetime"})
		return SleepRecord{}, false
	}
	wokeUp, err := time.Parse(time.RFC3339, strings.TrimSpace(in.WokeUpAt))
	if err != nil {
		reply(w, 400, map[string]string{"error": "woke_up_at must be a valid RFC3339 datetime"})
		return SleepRecord{}, false
	}
	if wokeUp.Before(fellAsleep) {
		reply(w, 400, map[string]string{"error": "woke_up_at must not be before fell_asleep_at"})
		return SleepRecord{}, false
	}
	sleepType := strings.TrimSpace(in.Type)
	if sleepType != "day" && sleepType != "night" {
		reply(w, 400, map[string]string{"error": "type must be \"day\" or \"night\""})
		return SleepRecord{}, false
	}
	if in.Quality == nil {
		reply(w, 400, map[string]string{"error": "quality is required"})
		return SleepRecord{}, false
	}
	if in.Natural == nil {
		reply(w, 400, map[string]string{"error": "natural is required"})
		return SleepRecord{}, false
	}
	return SleepRecord{
		FellAsleepAt: fellAsleep.Format(time.RFC3339),
		WokeUpAt:     wokeUp.Format(time.RFC3339),
		Type:         sleepType,
		Quality:      *in.Quality,
		Natural:      *in.Natural,
	}, true
}

func readText(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Text string `json:"text"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || strings.TrimSpace(in.Text) == "" {
		reply(w, 400, map[string]string{"error": "text is required"})
		return "", false
	}
	return strings.TrimSpace(in.Text), true
}

func listNotes(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(r.Context(), "SELECT id, text, created FROM labapi_notes ORDER BY id DESC LIMIT 50")
	if err != nil {
		fail(w, 500, err)
		return
	}
	notes, err := pgx.CollectRows(rows, pgx.RowToStructByName[Note])
	if err != nil {
		fail(w, 500, err)
		return
	}
	reply(w, 200, notes)
}

func addNote(w http.ResponseWriter, r *http.Request) {
	text, ok := readText(w, r)
	if !ok {
		return
	}
	var n Note
	err := db.QueryRow(r.Context(), "INSERT INTO labapi_notes (text) VALUES ($1) RETURNING id, text, created", text).
		Scan(&n.ID, &n.Text, &n.Created)
	if err != nil {
		fail(w, 500, err)
		return
	}
	reply(w, 201, n)
}

func health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	pg, pbOK := db.Ping(ctx) == nil, false
	req, err := http.NewRequestWithContext(ctx, "GET", pbURL+"/api/health", nil)
	if err == nil {
		if res, err := hc.Do(req); err == nil {
			res.Body.Close()
			pbOK = res.StatusCode == 200
		}
	}
	code := 200
	if !pg || !pbOK {
		code = 503
	}
	reply(w, code, map[string]bool{"postgres": pg, "pocketbase": pbOK})
}
