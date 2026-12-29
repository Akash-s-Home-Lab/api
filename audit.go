package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type AuditEntry struct {
	Source  string `json:"source"`
	Event   string `json:"event"`
	Level   string `json:"level"`
	Status  string `json:"status,omitempty"`
	Message string `json:"message"`
	Actor   string `json:"actor,omitempty"`
	Details any    `json:"details,omitempty"`
}

func auditCollection() string {
	if c := strings.TrimSpace(os.Getenv("PB_AUDIT_COLLECTION")); c != "" {
		return url.PathEscape(c)
	}
	return "audit"
}

func auditRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /audit", func(w http.ResponseWriter, r *http.Request) {
		q := url.Values{"sort": {"-created"}, "perPage": {"50"}}
		if v := r.URL.Query().Get("perPage"); v != "" {
			q.Set("perPage", v)
		}
		if v := r.URL.Query().Get("page"); v != "" {
			q.Set("page", v)
		}
		if v := r.URL.Query().Get("filter"); v != "" {
			q.Set("filter", v)
		}
		pb(w, r, "GET", "/api/collections/"+auditCollection()+"/records?"+q.Encode(), nil)
	})

	m.HandleFunc("POST /audit", func(w http.ResponseWriter, r *http.Request) {
		var in AuditEntry
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			reply(w, 400, map[string]string{"error": "invalid json"})
			return
		}
		in.Source = strings.TrimSpace(in.Source)
		in.Event = strings.TrimSpace(in.Event)
		in.Level = strings.TrimSpace(in.Level)
		in.Status = strings.TrimSpace(in.Status)
		in.Message = strings.TrimSpace(in.Message)
		in.Actor = strings.TrimSpace(in.Actor)

		if in.Source == "" || in.Event == "" || in.Message == "" {
			reply(w, 400, map[string]string{"error": "source, event, and message are required"})
			return
		}
		if in.Level == "" {
			in.Level = "info"
		}
		switch in.Level {
		case "info", "warn", "error", "critical":
		default:
			reply(w, 400, map[string]string{"error": "level must be info, warn, error, or critical"})
			return
		}
		if in.Status != "" && in.Status != "success" && in.Status != "failure" {
			reply(w, 400, map[string]string{"error": "status must be success or failure"})
			return
		}

		b, _ := json.Marshal(in)
		pb(w, r, "POST", "/api/collections/"+auditCollection()+"/records", bytes.NewReader(b))
	})
}

func auditLog(source, event, level, status, message, actor string, details any) {
	if pbURL == "" {
		return
	}
	entry := AuditEntry{
		Source:  source,
		Event:   event,
		Level:   level,
		Status:  status,
		Message: message,
		Actor:   actor,
		Details: details,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "POST", pbURL+"/api/collections/"+auditCollection()+"/records", bytes.NewReader(b))
		if err != nil {
			log.Printf("audit build error: %v", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		if t := os.Getenv("PB_TOKEN"); t != "" {
			req.Header.Set("Authorization", t)
		}
		res, err := hc.Do(req)
		if err != nil {
			log.Printf("audit send error: %v", err)
			return
		}
		res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			log.Printf("audit pocketbase status: %d", res.StatusCode)
		}
	}()
}
