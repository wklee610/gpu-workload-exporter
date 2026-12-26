package metadata

import (
	"path/filepath"
	"strings"
	"testing"
)

var cid = strings.Repeat("af", 32)

func TestDockerCgroups(t *testing.T) {
	for input, want := range map[string]string{
		"0::/system.slice/docker-" + cid + ".scope\n":             cid,
		"1:cpu:/docker/" + cid + "/tasks\n":                       cid,
		"0::/user.slice/user-1000.slice/docker-" + cid + ".scope": cid,
		"0::/other/" + cid + "\n":                                 "",
		"1:cpu:/docker/not-an-id":                                 "",
		"0::/docker/" + cid + "a":                                 "",
	} {
		if got := dockerID(input); got != want {
			t.Fatalf("%q: %q", input, got)
		}
	}
}

func TestReusedPID(t *testing.T) {
	calls := 0
	read := func(p string) ([]byte, error) {
		if filepath.Base(p) == "stat" {
			calls++
			if calls == 2 {
				return []byte("42 (new) S " + strings.Repeat("0 ", 18) + "11"), nil
			}
		}
		return []byte("42 (task) S " + strings.Repeat("0 ", 18) + "10"), nil
	}
	id, ok := readIdentity(read, "42", nil, true)
	if ok || id != (Identity{}) {
		t.Fatal("attributed a reused PID")
	}
}

func TestQuotedArguments(t *testing.T) {
	got := quoteCommand("train\x00it's\x00\x00")
	if got != "train 'it'\"'\"'s' ''" {
		t.Fatalf("unexpected argv: %q", got)
	}
}
