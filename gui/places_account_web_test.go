//go:build service

package main

import (
	"testing"

	"github.com/salvanza/salvanza_client/gui/webui"
)

// The web call carries whether the computer's own sign-in let the account in.
func TestWebActorCarriesSystemSignIn(t *testing.T) {
	c := webui.NewCaller("alice", "10.0.0.1", nil, nil)
	c.System = true
	if who := webActorOf(c); !who.System || who.Account != "alice" {
		t.Errorf("actor %+v", who)
	}
	c.System = false
	if webActorOf(c).System {
		t.Error("System set for another sign-in")
	}
}
