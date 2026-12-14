package main

import (
	"testing"
	"time"
)

func TestInkSignature(t *testing.T) {
	for _, x := range []struct {
		extra uintptr
		want  bool
	}{{0, false}, {0xff515700, true}, {0xff515701, true}, {0xff515780, false}, {0xff515781, false}, {0xff515600, false}} {
		if got := isInkPen(x.extra); got != x.want {
			t.Fatalf("%x: %v", x.extra, got)
		}
	}
}
func TestStrictIntervals(t *testing.T) {
	x := Tracker{Limit: time.Second}
	a := time.Now()
	x.Event(a)
	x.Event(a.Add(300 * time.Millisecond))
	x.Reset()
	x.Event(a.Add(10 * time.Second))
	x.Event(a.Add(10*time.Second + 200*time.Millisecond))
	x.Reset()
	if x.Session != int64(500*time.Millisecond) {
		t.Fatal(x.Session)
	}
	x.Event(a.Add(20 * time.Second))
	x.Event(a.Add(25 * time.Second))
	if x.Session != int64(500*time.Millisecond) {
		t.Fatal("idle counted", x.Session)
	}
}
