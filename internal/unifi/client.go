package unifi

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"time"
)

type APIStyle int

const (
	StyleUnknown APIStyle = iota
	StyleUnifiOS
	StyleLegacy
)

type Config struct {
	BaseURL            string
	Username           string
	Password           string
	Site               string
	InsecureSkipVerify bool
	Timeout            time.Duration
}

type Client struct {
	httpClient *http.Client
	baseURL    string
	username   string
	password   string
	site       string
	style      APIStyle
}

func NewClient(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, errors.New("base URL is required")
	}
	if strings.TrimSpace(cfg.Username) == "" {
		return nil, errors.New("username is required")
	}
	if strings.TrimSpace(cfg.Password) == "" {
		return nil, errors.New("password is required")
	}
	site := cfg.Site
	if strings.TrimSpace(site) == "" {
		site = "default"
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("create cookie jar: %w", err)
	}

	httpClient := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.InsecureSkipVerify},
		},
		Jar: jar,
	}

	return &Client{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(cfg.BaseURL, "/"),
		username:   cfg.Username,
		password:   cfg.Password,
		site:       site,
		style:      StyleUnknown,
	}, nil
}

func (c *Client) DetectAndLogin(ctx context.Context) error {
	if err := c.login(ctx, StyleUnifiOS); err == nil {
		c.style = StyleUnifiOS
		return nil
	}
	if err := c.login(ctx, StyleLegacy); err == nil {
		c.style = StyleLegacy
		return nil
	}
	return errors.New("unable to authenticate with UniFi OS or legacy API")
}

func (c *Client) GetPortSpeedMbps(ctx context.Context, deviceMAC string, portIdx int) (int, error) {
	if c.style == StyleUnknown {
		if err := c.DetectAndLogin(ctx); err != nil {
			return 0, err
		}
	}

	devices, err := c.fetchDevices(ctx)
	if err != nil {
		if reloginErr := c.DetectAndLogin(ctx); reloginErr != nil {
			return 0, err
		}
		devices, err = c.fetchDevices(ctx)
		if err != nil {
			return 0, err
		}
	}

	deviceMAC = strings.ToLower(deviceMAC)
	for _, dev := range devices {
		mac, _ := dev["mac"].(string)
		if strings.ToLower(mac) != deviceMAC {
			continue
		}

		portTable, ok := dev["port_table"].([]any)
		if !ok {
			return 0, fmt.Errorf("device %s has no port_table", deviceMAC)
		}
		for _, p := range portTable {
			pMap, ok := p.(map[string]any)
			if !ok {
				continue
			}
			idx, ok := asInt(pMap["port_idx"])
			if !ok || idx != portIdx {
				continue
			}
			speed, ok := speedFromPortEntry(pMap)
			if !ok {
				return 0, fmt.Errorf("speed not available for device %s port %d", deviceMAC, portIdx)
			}
			return speed, nil
		}

		return 0, fmt.Errorf("port index %d not found on device %s", portIdx, deviceMAC)
	}

	return 0, fmt.Errorf("device MAC %s not found", deviceMAC)
}

func (c *Client) login(ctx context.Context, style APIStyle) error {
	body, err := json.Marshal(map[string]string{
		"username": c.username,
		"password": c.password,
	})
	if err != nil {
		return fmt.Errorf("marshal login payload: %w", err)
	}

	path := "/api/login"
	if style == StyleUnifiOS {
		path = "/api/auth/login"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create login request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("login failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (c *Client) fetchDevices(ctx context.Context) ([]map[string]any, error) {
	path := ""
	switch c.style {
	case StyleUnifiOS:
		path = fmt.Sprintf("/proxy/network/api/s/%s/stat/device", c.site)
	case StyleLegacy:
		path = fmt.Sprintf("/api/s/%s/stat/device", c.site)
	default:
		return nil, errors.New("api style not selected")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("create devices request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("devices request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("devices request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var wrapper struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrapper); err != nil {
		return nil, fmt.Errorf("decode devices response: %w", err)
	}
	return wrapper.Data, nil
}

func speedFromPortEntry(port map[string]any) (int, bool) {
	candidates := []string{"speed", "speed_mbps", "link_speed"}
	for _, key := range candidates {
		if v, ok := port[key]; ok {
			if i, ok := asInt(v); ok {
				if i > 0 {
					return i, true
				}
			}
			if s, ok := v.(string); ok {
				if i := parseSpeedString(s); i > 0 {
					return i, true
				}
			}
		}
	}

	if up, ok := port["up"].(bool); ok && !up {
		return 0, true
	}
	return 0, false
}

func parseSpeedString(s string) int {
	s = strings.TrimSpace(strings.ToLower(s))
	switch {
	case strings.Contains(s, "10000") || strings.Contains(s, "10g"):
		return 10000
	case strings.Contains(s, "5000") || strings.Contains(s, "5g"):
		return 5000
	case strings.Contains(s, "2500") || strings.Contains(s, "2.5g"):
		return 2500
	case strings.Contains(s, "1000") || strings.Contains(s, "1g") || strings.Contains(s, "gbe"):
		return 1000
	case strings.Contains(s, "100") || strings.Contains(s, "fe"):
		return 100
	}
	return 0
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		if err == nil {
			return int(i), true
		}
		f, err := n.Float64()
		if err == nil {
			return int(f), true
		}
	case string:
		n = strings.TrimSpace(n)
		if n == "" {
			return 0, false
		}
		i, err := strconv.Atoi(n)
		if err == nil {
			return i, true
		}
	}
	return 0, false
}
