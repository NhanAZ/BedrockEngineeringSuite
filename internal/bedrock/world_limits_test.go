package bedrock

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"testing"
)

func TestWorldLimitReportsObservedResource(t *testing.T) {
	w := biomeTestWorld(t)
	w.spawned = 16384
	if err := w.checkLimits(); err != nil {
		t.Fatal(err)
	}
	w.spawned++
	var limit *WorldLimitError
	if err := w.checkLimits(); !errors.As(err, &limit) || limit.Resource != "entity_spawns" ||
		limit.Limit != 16384 || limit.Observed != 16385 || limit.Unit != "spawns" {
		t.Fatalf("limit = %+v, error = %v", limit, err)
	}
	pages := &terrainPages{written: 8 << 30}
	var ids [sectionVolume]uint32
	pages.put([]byte("key"), &ids, nil)
	if !errors.As(pages.err, &limit) || limit.Resource != "scratch_writes" || limit.Observed <= limit.Limit {
		t.Fatalf("scratch limit = %+v, error = %v", limit, pages.err)
	}
}

type cancelAfterWorldChecks struct {
	context.Context
	cancel context.CancelFunc
	checks atomic.Int32
}

func (c *cancelAfterWorldChecks) Err() error {
	if c.checks.Add(1) == 4 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestWorldExportCancellationCleansDatabase(t *testing.T) {
	w := testSave(t)
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMPDIR", tmp)
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelAfterWorldChecks{Context: parent, cancel: cancel}
	var out bytes.Buffer
	err := w.WriteMCWorldContext(ctx, &out, io.Discard)
	if !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("canceled export: %v, output bytes %d", err, out.Len())
	}
	files, err := os.ReadDir(tmp)
	if err != nil || len(files) != 0 {
		t.Fatalf("temporary database was not removed: %v, %v", files, err)
	}
	if err := w.FinishSourceContext(parent, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled source: %v", err)
	}
	if _, err := (worldContextReader{ctx: parent, Reader: bytes.NewReader([]byte{1})}).Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled archive read: %v", err)
	}
}
