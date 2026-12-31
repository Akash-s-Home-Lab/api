package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

func discordRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /discord", sendDiscordWebhook)
}

func sendDiscordWebhook(w http.ResponseWriter, r *http.Request) {
	webhookURL := strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL"))
	if webhookURL == "" {
		fail(w, 503, errors.New("discord webhook not configured (DISCORD_WEBHOOK_URL)"))
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		fail(w, 400, err)
		return
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		reply(w, 400, map[string]string{"error": "invalid json"})
		return
	}

	content, _ := payload["content"].(string)
	embeds, _ := payload["embeds"].([]any)
	if strings.TrimSpace(content) == "" && len(embeds) == 0 {
		reply(w, 400, map[string]string{"error": "content or embeds is required"})
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), "POST", webhookURL, bytes.NewReader(body))
	if err != nil {
		fail(w, 500, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := hc.Do(req)
	if err != nil {
		auditLog("discord", "discord.error", "error", "failure", "Discord webhook request failed", "labapi", map[string]string{"error": err.Error()})
		fail(w, 502, err)
		return
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		resBody, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		log.Printf("discord webhook error (%d): %s", res.StatusCode, string(resBody))
		auditLog("discord", "discord.error", "error", "failure", "Discord webhook returned non-2xx status", "labapi", map[string]any{"status": res.StatusCode, "body": string(resBody)})
		reply(w, 502, map[string]string{"error": "discord webhook failed"})
		return
	}

	auditLog("discord", "discord.sent", "info", "success", "Discord webhook message sent", "labapi", nil)
	reply(w, 200, map[string]string{"status": "sent"})
}

// notifyDiscord only logs its own failures. It must never report them through
// Discord again, or one outage would loop.
func notifyDiscord(content string) {
	webhookURL := strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL"))
	if webhookURL == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, _ := json.Marshal(map[string]string{"content": content})
	req, err := http.NewRequestWithContext(ctx, "POST", webhookURL, bytes.NewReader(b))
	if err != nil {
		log.Println("discord notify: could not build request")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := hc.Do(req)
	if err != nil {
		// a *url.Error repeats the secret webhook URL, so log only its cause
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		log.Printf("discord notify error: %v", err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		log.Printf("discord notify status: %d", res.StatusCode)
	}
}

var (
	notifyMu   sync.Mutex
	notifiedAt = map[string]time.Time{}
)

// notifyDiscordOnce skips a message whose key was sent in the last 30 minutes,
// because Grafana repeats a call every few minutes until the battery recovers
func notifyDiscordOnce(key, content string) {
	notifyMu.Lock()
	recent := time.Since(notifiedAt[key]) < 30*time.Minute
	if !recent {
		notifiedAt[key] = time.Now()
	}
	notifyMu.Unlock()
	if !recent {
		notifyDiscord(content)
	}
}
