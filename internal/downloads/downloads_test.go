package downloads

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSlotsOverlapExpiryAndCancellation(t *testing.T) {
	m := New(nil)
	ctx := t.Context()
	if err := m.Configure(ctx, Policy{Global: 4, Slots: 2, Limits: map[string]int{"a": 1}}); err != nil {
		t.Fatal(err)
	}
	begin := func(id string) (*Transfer, error) { return m.Start(ctx, id, "file", "v", Item{Size: 100}, true) }
	a, err := begin("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = begin("a"); !errors.Is(err, ErrBusy) {
		t.Fatal("duplicate account admitted")
	}
	b, err := begin("b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = begin("c"); !errors.Is(err, ErrBusy) {
		t.Fatal("global limit bypassed")
	}
	start := time.Now()
	if err = a.Wait(ctx, 64<<10); err != nil || time.Since(start) < 60*time.Millisecond {
		t.Fatal("per-user pacing", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if !errors.Is(b.Wait(canceled, 1<<20), context.Canceled) {
		t.Fatal("cancellation ignored")
	}
	a.Add(70, 30)
	a.Add(0, 20)
	a.Add(10, 65)
	a.Add(0, 10)
	if a.Covered != 100 || a.Served != 125 || len(a.Ranges) != 1 {
		t.Fatal(a.Record)
	}
	if err = a.Save(true); err != nil {
		t.Fatal(err)
	}
	again, err := begin("a")
	if err != nil || again.ID != a.ID {
		t.Fatal("duplicate completion")
	}
	old := m.records[b.ID]
	old.expires = time.Now().Add(-time.Second)
	m.records[b.ID] = old
	if _, err = begin("b"); err != nil {
		t.Fatal(err)
	}
	if b.Save(true) == nil {
		t.Fatal("old lease overwrote new lease")
	}
}
