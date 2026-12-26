package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type identity struct {
	UID         string  `json:"uid"`
	Username    string  `json:"username"`
	Process     string  `json:"process"`
	ContainerID string  `json:"container_id"`
	Start       *uint64 `json:"start_ticks"`
	Command     string  `json:"command"`
}

type container struct {
	Name    string `json:"name"`
	Image   string `json:"image"`
	ImageID string `json:"image_id"`
}

var (
	dockerPattern = regexp.MustCompile(`(?m)(?:/docker/|/docker-)([a-f0-9]{64})(?:\.scope)?(?:/|$)`)
	uidPattern    = regexp.MustCompile(`(?m)^Uid:[ \t]*[0-9]+[ \t]+([0-9]+)`)
	shellSafe     = regexp.MustCompile(`^[a-zA-Z0-9_@%+=:,./-]+$`)
)

func dockerID(s string) string {
	if m := dockerPattern.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func passwdNames(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	users := map[string]string{}
	for line := range strings.SplitSeq(strings.ToValidUTF8(string(data), "�"), "\n") {
		fields := strings.SplitN(line, ":", 4)
		if len(fields) < 3 {
			continue
		}
		uid := fields[2]
		if _, err := strconv.ParseUint(uid, 10, 32); err == nil {
			if _, ok := users[uid]; !ok {
				users[uid] = fields[0]
			}
		}
	}
	return users, nil
}

// Quote argv like shlex.join. Never pass the reconstructed text to a shell.
func quoteCommand(raw string) string {
	raw = strings.TrimSuffix(raw, "\x00")
	if raw == "" {
		return ""
	}
	args := strings.Split(raw, "\x00")
	for i, arg := range args {
		if !shellSafe.MatchString(arg) {
			args[i] = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		}
	}
	return strings.Join(args, " ")
}

func startTicks(stat string) (uint64, bool) {
	// Field 2 (comm) can itself include spaces and closing parentheses.
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return 0, false
	}
	fields := strings.Fields(stat[i+1:])
	if len(fields) < 20 {
		return 0, false
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	return ticks, err == nil
}

func readIdentity(readFile func(string) ([]byte, error), dir string, users map[string]string, command bool) (identity, bool) {
	complete := true
	read := func(name string) string {
		b, err := readFile(filepath.Join(dir, name))
		if err != nil {
			complete = false
			return ""
		}
		return strings.ToValidUTF8(string(b), "�")
	}
	start, ok := startTicks(read("stat"))
	if !ok {
		return identity{}, false
	}
	id := identity{Start: &start}
	if u := uidPattern.FindStringSubmatch(read("status")); u != nil {
		id.UID = u[1]
		id.Username = users[id.UID]
		if id.Username == "" {
			id.Username = id.UID
		}
	}
	id.Process = strings.TrimSuffix(read("comm"), "\n")
	id.ContainerID = dockerID(read("cgroup"))
	if command {
		id.Command = quoteCommand(read("cmdline"))
		complete = complete && id.Command != ""
	}
	// Drop the identity if the PID exited or was reused during these reads.
	if end, ok := startTicks(read("stat")); !ok || end != start {
		return identity{}, false
	}
	return id, complete && id.UID != "" && id.Process != ""
}

// Only read the container list, once per poll. Never follow redirects or
// retain Docker command lines, environment variables or unrelated containers.
func dockerList(ctx context.Context, path string, wanted map[string]bool) (map[string]*container, error) {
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
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 64<<20))
	if dec.Decode(&rows) != nil || rows == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid Docker response")
	}
	result := map[string]*container{}
	for _, row := range rows {
		if !wanted[row.ID] || row.Image == "" {
			continue
		}
		var name string
		if len(row.Names) > 0 {
			name = strings.TrimLeft(row.Names[0], "/")
		}
		result[row.ID] = &container{name, row.Image, row.ImageID}
	}
	return result, nil
}
