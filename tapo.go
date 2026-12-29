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
	ip := os.Getenv("TAPO_IP")
	email := os.Getenv("TAPO_EMAIL")
	password := os.Getenv("TAPO_PASSWORD")
	if ip == "" || email == "" || password == "" {
		fail(w, 503, errors.New("tapo credentials not configured (TAPO_IP, TAPO_EMAIL, TAPO_PASSWORD)"))
		return
	}

	client, err := tapogo.NewTapo(ip, email, password, &tapogo.TapoOptions{})
	if err != nil {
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
		fail(w, 502, err)
		return
	}

	reply(w, 200, map[string]string{"status": status})
}
