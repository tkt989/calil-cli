package quota

import (
	"context"
	"testing"
	"time"
)

func TestQuotaPersistsAcrossInstances(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	l := NewAt("a",dir)
	now := time.Now()
	l.now = func() time.Time { return now }
	if err := l.Consume(ctx,"check",999); err != nil {
		t.Fatal(err)
	}
	other := NewAt("a",dir)
	other.now = l.now
	if err := other.Consume(ctx,"check",1); err != nil {
		t.Fatal(err)
	}
	if err := other.Consume(ctx,"check",1); err == nil {
		t.Fatal("expected quota error")
	}
	if err := other.Consume(ctx,"library",1); err != nil {
		t.Fatal(err)
	}
	if err := NewAt("b",dir).Consume(ctx,"check",1); err != nil {
		t.Fatal(err)
	}
	other.now = func() time.Time { return now.Add(time.Hour+time.Second) }
	if err := other.Consume(ctx,"check",1000); err != nil {
		t.Fatal(err)
	}
}
