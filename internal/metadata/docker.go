package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const DefaultDockerOwnerLabel = "gpu.owner"

// Limit self-reported label values to short account identifiers. Never
// forward arbitrary labels, free-form descriptions or control characters.
var ownerPattern = regexp.MustCompile(`^[\p{L}\p{M}\p{N}_.@+$\\-]{1,128}$`)

type Container struct {
	Name    string `json:"name"`
	Image   string `json:"image"`
	ImageID string `json:"image_id"`
	Owner   string `json:"-"`
}

// DockerList fetches the selected containers in one request without following
// redirects or retaining Docker commands and environment variables.
func DockerList(ctx context.Context, path string, wanted map[string]bool, ownerLabel string) (map[string]*Container, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/containers/json", nil)
	if err != nil {
		return nil, err
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return nil, errors.New("Docker socket unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Docker HTTP %d", resp.StatusCode)
	}
	var rows []struct {
		ID      string `json:"Id"`
		Names   []string
		Image   string
		ImageID string
		Labels  map[string]string
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 64<<20))
	if dec.Decode(&rows) != nil || rows == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid Docker response")
	}
	result := map[string]*Container{}
	for _, row := range rows {
		if !wanted[row.ID] || row.Image == "" {
			continue
		}
		var name string
		if len(row.Names) > 0 {
			name = strings.TrimLeft(row.Names[0], "/")
		}
		container := &Container{Name: name, Image: row.Image, ImageID: row.ImageID}
		if owner := row.Labels[ownerLabel]; ownerLabel != "" && ownerPattern.MatchString(owner) {
			container.Owner = owner
		}
		result[row.ID] = container
	}
	return result, nil
}
