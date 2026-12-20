// Package osc7577 builds Program Resume Protocol reports, which tell the
// terminal how to start a program again after the terminal restarts.
package osc7577

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// Resume reports argv as the command that brings pid back.
func Resume(token string, pid int, now time.Time, argv ...string) string {
	enc := make([]string, len(argv))
	for i, a := range argv {
		enc[i] = base64.StdEncoding.EncodeToString([]byte(a))
	}
	return report(token, head(pid, now)+":argv="+strings.Join(enc, ","))
}

// Clear withdraws pid's resume command.
func Clear(token string, pid int, now time.Time) string {
	return report(token, head(pid, now)+":clear=1")
}

func head(pid int, now time.Time) string {
	return "pid=" + strconv.Itoa(pid) + ":time=" + strconv.FormatInt(now.Unix(), 10)
}

func report(token, body string) string {
	return "\x1b]7577;" + body + ":mac=" + mac(token, body) + "\x1b\\"
}

func mac(token, body string) string {
	sum := sha256.Sum256([]byte(body + ":" + token))
	return hex.EncodeToString(sum[:])
}
