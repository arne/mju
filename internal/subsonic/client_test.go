package subsonic

import (
	"context"
	"strings"
	"testing"
)

func TestUnreachableKeepsTheTokenOut(t *testing.T) {
	c := New("http://unresolvable.invalid", "admin", "secret")
	err := c.Ping(context.Background())
	if !Unreachable(err) {
		t.Fatalf("want unreachable, got %v", err)
	}
	for _, leak := range []string{"t=", "s=", "u=admin"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("error holds %q: %v", leak, err)
		}
	}
}
