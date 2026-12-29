package main

import (
	"errors"
	"net/http"
	"os"

	"github.com/achetronic/tapogo/pkg/tapogo"
)

func tapoRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /tapo/on", func(w http.ResponseWriter, r *http.Request) {
		tapoPower(w, true)
	})
	m.HandleFunc("POST /tapo/off", func(w http.ResponseWriter, r *http.Request) {
		tapoPower(w, false)
	})
}

func tapoPower(w http.ResponseWriter, on bool) {
	action := "off"
	if on {
		action = "on"
	}
	ip := os.Getenv("TAPO_IP")
	email := os.Getenv("TAPO_EMAIL")
	password := os.Getenv("TAPO_PASSWORD")
	if ip == "" || email == "" || password == "" {
		auditLog("tapo", "tapo.error", "error", "failure", "Tapo credentials not configured", "labapi", map[string]string{"action": action})
		fail(w, 503, errors.New("tapo credentials not configured (TAPO_IP, TAPO_EMAIL, TAPO_PASSWORD)"))
		return
	}

	client, err := tapogo.NewTapo(ip, email, password, &tapogo.TapoOptions{})
	if err != nil {
		auditLog("tapo", "tapo.error", "error", "failure", "Failed to connect to Tapo smart plug", "labapi", map[string]string{"action": action, "error": err.Error()})
		fail(w, 502, err)
		return
	}

	var status string
	if on {
		_, err = client.TurnOn()
		status = "on"
	} else {
		_, err = client.TurnOff()
		status = "off"
	}
	if err != nil {
		auditLog("tapo", "tapo.error", "error", "failure", "Tapo command failed", "labapi", map[string]string{"action": action, "error": err.Error()})
		fail(w, 502, err)
		return
	}

	if on {
		auditLog("tapo", "tapo.on", "info", "success", "Tapo smart plug turned ON", "labapi", nil)
		notifyDiscordAsync("🔌 **Tapo Smart Plug turned ON**\nBattery fell below 15% — charging started.")
	} else {
		auditLog("tapo", "tapo.off", "info", "success", "Tapo smart plug turned OFF", "labapi", nil)
		notifyDiscordAsync("🔋 **Tapo Smart Plug turned OFF**\nBattery reached 100% — charging stopped.")
	}

	reply(w, 200, map[string]string{"status": status})
}
