package main

// The router can give the plug a new IP at any time, so TAPO_IP is only where
// to look first. If the plug is not there, its /24 network is scanned for it.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/achetronic/tapogo/pkg/tapogo"
)

var (
	tapoMu     sync.Mutex
	tapoLastIP string // where the plug was last found
)

// connectTapo returns a client for the plug, wherever it is on the network
func connectTapo(hint, email, password string) (*tapogo.Tapo, error) {
	tapoMu.Lock()
	defer tapoMu.Unlock()

	mac := os.Getenv("TAPO_MAC")
	first := tapoLastIP
	if first == "" {
		first = hint
	}
	client, _, err := openPlug(first, email, password, mac)
	if err == nil {
		tapoLastIP = first
		return client, nil
	}
	log.Printf("tapo: no plug at %s (%v), scanning the network", first, err)

	var clients []*tapogo.Tapo
	var ips, found []string
	for _, ip := range scanKlap(hint) {
		c, gotMAC, err := openPlug(ip, email, password, mac)
		if err != nil {
			log.Printf("tapo: skipping %s: %v", ip, err)
			continue
		}
		clients = append(clients, c)
		ips = append(ips, ip)
		found = append(found, ip+" ("+gotMAC+")")
	}
	switch len(clients) {
	case 0:
		return nil, fmt.Errorf("tapo plug not found near %s", hint)
	case 1:
		tapoLastIP = ips[0]
		log.Printf("tapo: found plug at %s", found[0])
		return clients[0], nil
	}
	// never guess which of several plugs to switch
	return nil, errors.New("several tapo plugs found, set TAPO_MAC to one of: " + strings.Join(found, ", "))
}

// openPlug logs in to ip and checks that it is the wanted plug
func openPlug(ip, email, password, wantMAC string) (*tapogo.Tapo, string, error) {
	// the library crashes on replies from devices that are not Tapo
	if !speaksKlap(ip) {
		return nil, "", errors.New("no tapo device answering")
	}
	client, err := tapogo.NewTapo(ip, email, password, &tapogo.TapoOptions{})
	if err != nil {
		return nil, "", err
	}
	info, err := client.DeviceInfo()
	if err != nil {
		return nil, "", err
	}
	if info == nil || info.Result == nil || info.ErrorCode != 0 {
		return nil, "", errors.New("could not read device info")
	}
	if !strings.Contains(info.Result.Type, "PLUG") {
		return nil, "", fmt.Errorf("not a plug: %s", info.Result.Type)
	}
	if wantMAC != "" && normalizeMAC(info.Result.Mac) != normalizeMAC(wantMAC) {
		return nil, "", fmt.Errorf("different plug: %s", info.Result.Mac)
	}
	return client, info.Result.Mac, nil
}

func normalizeMAC(s string) string {
	return strings.ToLower(strings.NewReplacer(":", "", "-", "").Replace(s))
}

// speaksKlap reports whether ip answers the first Tapo handshake step.
// No credentials are sent.
func speaksKlap(ip string) bool {
	c := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := c.Post("http://"+ip+"/app/handshake1", "application/octet-stream", bytes.NewReader(make([]byte, 16)))
	if err != nil {
		return false
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 64))
	return err == nil && res.StatusCode == 200 && len(body) == 48
}

// scanKlap lists the Tapo devices in the /24 around hint
func scanKlap(hint string) []string {
	base := net.ParseIP(hint).To4()
	if base == nil {
		return nil
	}
	var (
		wg    sync.WaitGroup
		hits  [255]string
		slots = make(chan struct{}, 64)
	)
	for i := 1; i < 255; i++ {
		ip := net.IPv4(base[0], base[1], base[2], byte(i)).String()
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if speaksKlap(ip) {
				hits[i] = ip
			}
		}()
	}
	wg.Wait()

	var ips []string
	for _, ip := range hits {
		if ip != "" {
			ips = append(ips, ip)
		}
	}
	return ips
}
