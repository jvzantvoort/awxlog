package awx

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jvzantvoort/awxlog/internal/config"
)

// API base candidates (R2): AWX / Ascender / AAP <= 2.4, then AAP 2.5+ gateway.
var apiCandidates = []string{"/api/v2/", "/api/controller/v2/"}

// Detect discovers the API base path and server type once per client.
func (c *Client) Detect(ctx context.Context) error {
	c.mu.Lock()
	if c.detected {
		c.mu.Unlock()
		return nil
	}
	configured := c.apiPath
	c.mu.Unlock()

	var ping struct {
		Version string `json:"version"`
	}
	candidates := apiCandidates
	if configured != "" {
		candidates = []string{configured}
	}
	var lastErr error
	found := ""
	for _, cand := range candidates {
		u, err := c.resolve(cand+"ping/", nil)
		if err != nil {
			return err
		}
		raw, err := c.getJSONRaw(ctx, u.String(), nil, nil)
		if err != nil {
			lastErr = err
			if IsNotFound(err) {
				continue
			}
			return err
		}
		if json.Unmarshal(raw, &ping) != nil || ping.Version == "" {
			// gateway landing pages answer 200 with something else
			lastErr = &APIError{Server: c.Name, Status: 404, Path: cand + "ping/"}
			continue
		}
		found = cand
		break
	}
	if found == "" {
		return lastErr
	}

	c.mu.Lock()
	c.apiPath = found
	c.detected = true
	c.ServerVersion = ping.Version
	c.mu.Unlock()

	c.ServerType = c.cfg.Type
	if c.ServerType == "" || c.ServerType == config.TypeAuto {
		c.ServerType = c.guessType(ctx, found)
	}
	c.log.Debug("detected server", "server", c.Name, "api_path", found, "type", c.ServerType, "version", c.ServerVersion)
	return nil
}

// guessType is informational only (R2).
func (c *Client) guessType(ctx context.Context, apiPath string) string {
	if strings.Contains(apiPath, "/controller/") {
		return config.TypeAAP
	}
	raw, err := c.getJSONRaw(ctx, apiPath+"config/", nil, nil)
	if err != nil {
		return config.TypeAWX
	}
	low := strings.ToLower(string(raw))
	switch {
	case strings.Contains(low, "ascender"):
		return config.TypeAscender
	case strings.Contains(low, "red hat ansible automation platform"), strings.Contains(low, "ansible automation platform"):
		return config.TypeAAP
	}
	return config.TypeAWX
}
