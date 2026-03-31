package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"unifi-monitor-port-speed/internal/monitor"
	"unifi-monitor-port-speed/internal/unifi"
)

type appConfig struct {
	BaseURL            string
	Username           string
	Password           string
	Site               string
	DeviceMAC          string
	PortIdx            int
	PollInterval       time.Duration
	Verbose            bool
	InsecureSkipVerify bool
}

func main() {
	logger := log.New(os.Stderr, "", 0)

	cfg, err := loadConfig()
	if err != nil {
		logger.Fatalf("config error: %v", err)
	}

	client, err := unifi.NewClient(unifi.Config{
		BaseURL:            cfg.BaseURL,
		Username:           cfg.Username,
		Password:           cfg.Password,
		Site:               cfg.Site,
		InsecureSkipVerify: cfg.InsecureSkipVerify,
	})
	if err != nil {
		logger.Fatalf("failed to initialize UniFi client: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	detector := monitor.NewTransitionDetector()
	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()

	logger.Printf("starting monitor for device=%s port_idx=%d interval=%s verbose=%t", cfg.DeviceMAC, cfg.PortIdx, cfg.PollInterval, cfg.Verbose)

	pollOnce := func() {
		pollCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()

		speed, err := client.GetPortSpeedMbps(pollCtx, cfg.DeviceMAC, cfg.PortIdx)
		if err != nil {
			logger.Printf("[%s] poll error: %v", time.Now().Format(time.RFC3339), err)
			return
		}

		state := monitor.ClassifySpeedMbps(speed)
		event := detector.Observe(state, speed)

		now := time.Now().Format(time.RFC3339)
		if cfg.Verbose {
			logger.Printf("[%s] OBSERVE device=%s port_idx=%d speed=%dMbps state=%s", now, cfg.DeviceMAC, cfg.PortIdx, speed, state.String())
		}
		if event.Alert {
			logger.Printf("[%s] ALERT device=%s port_idx=%d speed=%dMbps state=%s msg=%q", now, cfg.DeviceMAC, cfg.PortIdx, speed, state.String(), event.Message)
			return
		}
		if event.Recover {
			logger.Printf("[%s] INFO device=%s port_idx=%d speed=%dMbps state=%s msg=%q", now, cfg.DeviceMAC, cfg.PortIdx, speed, state.String(), event.Message)
		}
	}

	pollOnce()
	for {
		select {
		case <-ctx.Done():
			logger.Printf("shutting down")
			return
		case <-ticker.C:
			pollOnce()
		}
	}
}

func loadConfig() (appConfig, error) {
	cfg := appConfig{
		BaseURL:   strings.TrimSpace(os.Getenv("UNIFI_BASE_URL")),
		Username:  strings.TrimSpace(os.Getenv("UNIFI_USERNAME")),
		Password:  os.Getenv("UNIFI_PASSWORD"),
		Site:      strings.TrimSpace(os.Getenv("UNIFI_SITE")),
		DeviceMAC: strings.ToLower(strings.TrimSpace(os.Getenv("UNIFI_DEVICE_MAC"))),
	}

	if cfg.Site == "" {
		cfg.Site = "default"
	}

	portIdxRaw := strings.TrimSpace(os.Getenv("UNIFI_PORT_IDX"))
	if portIdxRaw == "" {
		return cfg, fmt.Errorf("UNIFI_PORT_IDX is required")
	}
	portIdx, err := strconv.Atoi(portIdxRaw)
	if err != nil {
		return cfg, fmt.Errorf("invalid UNIFI_PORT_IDX: %w", err)
	}
	cfg.PortIdx = portIdx

	intervalRaw := strings.TrimSpace(os.Getenv("POLL_INTERVAL"))
	if intervalRaw == "" {
		cfg.PollInterval = 15 * time.Second
	} else {
		d, err := time.ParseDuration(intervalRaw)
		if err != nil {
			return cfg, fmt.Errorf("invalid POLL_INTERVAL: %w", err)
		}
		if d < time.Second {
			return cfg, fmt.Errorf("POLL_INTERVAL must be at least 1s")
		}
		cfg.PollInterval = d
	}

	cfg.Verbose = parseBool(os.Getenv("VERBOSE"))
	cfg.InsecureSkipVerify = parseBool(os.Getenv("INSECURE_SKIP_TLS_VERIFY"))

	if cfg.BaseURL == "" {
		return cfg, fmt.Errorf("UNIFI_BASE_URL is required")
	}
	if cfg.Username == "" {
		return cfg, fmt.Errorf("UNIFI_USERNAME is required")
	}
	if cfg.Password == "" {
		return cfg, fmt.Errorf("UNIFI_PASSWORD is required")
	}
	if cfg.DeviceMAC == "" {
		return cfg, fmt.Errorf("UNIFI_DEVICE_MAC is required")
	}

	return cfg, nil
}

func parseBool(v string) bool {
	v = strings.TrimSpace(strings.ToLower(v))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
