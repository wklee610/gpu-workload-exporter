// Package metadata resolves host process and Docker identities.
package metadata

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Identity struct {
	UID             string  `json:"uid"`
	Username        string  `json:"username"`
	LoginUID        string  `json:"loginuid"`
	Initiator       string  `json:"initiator"`
	InitiatorSource string  `json:"initiator_source"`
	Process         string  `json:"process"`
	ContainerID     string  `json:"container_id"`
	Start           *uint64 `json:"start_ticks"`
	Command         string  `json:"command"`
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

func PasswdNames(path string) (map[string]string, error) {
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

// ReadIdentity checks the start time before and after reading a host PID.
func ReadIdentity(root string, pid uint32, users map[string]string, includeCommand bool) (Identity, bool) {
	return readIdentity(os.ReadFile, filepath.Join(root, strconv.FormatUint(uint64(pid), 10)), users, includeCommand)
}

func readIdentity(readFile func(string) ([]byte, error), dir string, users map[string]string, command bool) (Identity, bool) {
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
		return Identity{}, false
	}
	id := Identity{Start: &start}
	if u := uidPattern.FindStringSubmatch(read("status")); u != nil {
		id.UID = u[1]
		id.Username = users[id.UID]
		if id.Username == "" {
			id.Username = id.UID
		}
	}
	id.Process = strings.TrimSuffix(read("comm"), "\n")
	cgroup := read("cgroup")
	id.ContainerID = dockerID(cgroup)
	// An unreadable cgroup must not turn a container into a host login.
	if cgroup != "" {
		if raw, err := readFile(filepath.Join(dir, "loginuid")); err == nil {
			id.LoginUID = loginUID(string(raw))
		}
	}
	id.InitiatorSource = "unknown"
	if id.ContainerID == "" && id.LoginUID != "" {
		id.Initiator = users[id.LoginUID]
		if id.Initiator == "" {
			id.Initiator = id.LoginUID
		}
		id.InitiatorSource = "loginuid"
	}
	if command {
		id.Command = quoteCommand(read("cmdline"))
		complete = complete && id.Command != ""
	}
	// Drop the Identity if the PID exited or was reused during these reads.
	if end, ok := startTicks(read("stat")); !ok || end != start {
		return Identity{}, false
	}
	return id, complete && id.UID != "" && id.Process != ""
}

// loginUID is optional. PAM may not have set an audit UID, and some
// hosts disable this procfs entry entirely. 0 is a valid login UID.
func loginUID(raw string) string {
	n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 32)
	if err != nil || n == math.MaxUint32 {
		return ""
	}
	return strconv.FormatUint(n, 10)
}

func Uptime(root string) (float64, bool) {
	data, err := os.ReadFile(filepath.Join(root, "uptime"))
	fields := strings.Fields(string(data))
	if err != nil || len(fields) == 0 {
		return 0, false
	}
	up, err := strconv.ParseFloat(fields[0], 64)
	return up, err == nil && up >= 0 && !math.IsInf(up, 0)
}
