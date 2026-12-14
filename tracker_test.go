package main

import (
	"testing"
	"time"
)

func TestTracking(t *testing.T) {
	x := Tracker{Limit: 15 * time.Second}
	a := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	x.Event(a)
	if x.Session != 0 {
		t.Fatal("first event counted")
	}
	x.Event(a.Add(3 * time.Second))
	x.Event(a.Add(63 * time.Second))
	if x.Session != int64(3*time.Second) {
		t.Fatal(x.Session)
	}
	x.Event(a.Add(65 * time.Second))
	x.Reset()
	x.Event(a.Add(66 * time.Second))
	if x.Session != int64(5*time.Second) {
		t.Fatal(x.Session)
	}
}
func TestMidnight(t *testing.T) {
	x := Tracker{Limit: 15 * time.Second}
	a := time.Date(2026, 12, 14, 23, 59, 59, 0, time.Local)
	x.Event(a)
	x.Event(a.Add(3 * time.Second))
	if x.Days["2026-12-14"] != int64(time.Second) || x.Days["2026-12-15"] != int64(2*time.Second) {
		t.Fatal(x.Days)
	}
}
func TestLimit(t *testing.T) {
	x := Tracker{Limit: 5 * time.Second}
	a := time.Now()
	x.Event(a)
	x.Event(a)
	x.Event(a.Add(5 * time.Second))
	x.Event(a.Add(11 * time.Second))
	if x.Session != int64(5*time.Second) {
		t.Fatal(x.Session)
	}
	x.Reset()
	x.Event(a.Add(time.Hour))
	if x.Session != int64(5*time.Second) {
		t.Fatal(x.Session)
	}
}
