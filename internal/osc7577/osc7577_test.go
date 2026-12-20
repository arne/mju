package osc7577

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

func TestClear(t *testing.T) {
	sum := sha256.Sum256([]byte("pid=74877:time=1795543200:clear=1:dummy-token-replace-me"))
	want := "\x1b]7577;pid=74877:time=1795543200:clear=1:mac=" + hex.EncodeToString(sum[:]) + "\x1b\\"
	if got := Clear("dummy-token-replace-me", 74877, time.Unix(1795543200, 0)); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestResume(t *testing.T) {
	body := "pid=7:time=1795543200:argv=bWp1,cmVzdW1l"
	sum := sha256.Sum256([]byte(body + ":tok"))
	want := "\x1b]7577;" + body + ":mac=" + hex.EncodeToString(sum[:]) + "\x1b\\"
	if got := Resume("tok", 7, time.Unix(1795543200, 0), "mju", "resume"); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}
