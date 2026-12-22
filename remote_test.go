package main

import "testing"

func TestAction(t *testing.T) {
	cases := []struct {
		args          []string
		verb, payload string
		bad           bool
	}{
		{[]string{"toggle"}, "toggle", "", false},
		{[]string{"play"}, "play", "", false},
		{[]string{"play", "al-1", "3"}, "play", `{"album":"al-1","track":3}`, false},
		{[]string{"play", "al-1", "x"}, "", "", true},
		{[]string{"seek", "-10"}, "seek", `{"by":-10}`, false},
		{[]string{"seek"}, "", "", true},
		{[]string{"act", "seek", `{"to":30}`}, "seek", `{"to":30}`, false},
		{[]string{"act", "seek", `{to`}, "", "", true},
		{[]string{"dance"}, "", "", true},
	}
	for _, c := range cases {
		verb, payload, err := action(c.args[0], c.args[1:])
		if (err != nil) != c.bad || verb != c.verb || payload != c.payload {
			t.Errorf("%v: got %q %q %v", c.args, verb, payload, err)
		}
	}
}
