package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/achetronic/tapogo/api/types"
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
	action, announce := "off", "🔋 Battery full: turning the Tapo plug **OFF**."
	if on {
		action, announce = "on", "🔌 Battery low: turning the Tapo plug **ON**."
	}
	failed := func(code int, what string, err error) {
		auditLog("tapo", "tapo.error", "error", "failure", what, "labapi", map[string]string{"action": action, "error": err.Error()})
		notifyDiscordOnce("failed-"+action, fmt.Sprintf("⚠️ Could not turn the Tapo plug %s. %s: %v", strings.ToUpper(action), what, err))
		fail(w, code, err)
	}

	ip := os.Getenv("TAPO_IP")
	email := os.Getenv("TAPO_EMAIL")
	password := os.Getenv("TAPO_PASSWORD")
	if ip == "" || email == "" || password == "" {
		failed(503, "Tapo credentials not configured", errors.New("set TAPO_IP, TAPO_EMAIL and TAPO_PASSWORD"))
		return
	}

	notifyDiscordOnce(action, announce)

	client, err := connectTapo(ip, email, password)
	if err != nil {
		failed(502, "Failed to connect to Tapo smart plug", err)
		return
	}

	var res *types.ResponseSpec
	if on {
		res, err = client.TurnOn()
	} else {
		res, err = client.TurnOff()
	}
	if err == nil && (res == nil || res.ErrorCode != 0) {
		err = errors.New("the plug rejected the command")
	}
	if err != nil {
		failed(502, "Tapo command failed", err)
		return
	}

	auditLog("tapo", "tapo."+action, "info", "success", "Tapo smart plug turned "+strings.ToUpper(action), "labapi", nil)
	reply(w, 200, map[string]string{"status": action})
}
