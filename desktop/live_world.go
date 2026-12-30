package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrock"
	"github.com/NhanAZ/BedrockEngineeringSuite/internal/capture"
)

type liveWorldSession struct {
	path    string
	cursor  *capture.Cursor
	world   *bedrock.LiveWorld
	last    uint64
	failure error
}

type liveWorldManager struct {
	mu      sync.Mutex
	session *liveWorldSession
}

type liveWorldResponse struct {
	World    bedrock.LiveMap `json:"world"`
	Sequence uint64          `json:"sequence"`
	Pending  bool            `json:"pending"`
	Status   string          `json:"status"`
}

// WorldMap reads only the selected capture. It never opens a network session.
func (d *Desktop) WorldMap(path string, dimension int32, centered bool, x, z int32) (liveWorldResponse, error) {
	var result liveWorldResponse
	if path == "" {
		return result, errors.New("select a capture directory")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return result, err
	}
	manager := &d.liveWorld
	manager.mu.Lock()
	defer manager.mu.Unlock()
	if manager.session != nil && manager.session.path != path {
		_ = manager.session.cursor.Close()
		manager.session = nil
	}
	if manager.session == nil {
		cursor, err := capture.OpenCursor(path)
		if err != nil {
			return result, err
		}
		manifest, err := cursor.Manifest()
		if err != nil {
			_ = cursor.Close()
			return result, err
		}
		world, err := bedrock.NewLiveWorld(manifest)
		if err != nil {
			_ = cursor.Close()
			return result, err
		}
		manager.session = &liveWorldSession{path: path, cursor: cursor, world: world}
	}
	session := manager.session
	if session.failure != nil {
		return result, session.failure
	}
	const batch = 2048
	count := 0
	var addErr error
	manifest, _, err := session.cursor.Scan(context.Background(), session.last, func(e capture.Event) bool {
		session.last = e.Sequence
		count++
		addErr = session.world.Add(e, session.cursor)
		return addErr == nil && count < batch
	})
	if err = errors.Join(err, addErr); err != nil {
		session.failure = fmt.Errorf("live map stopped at event %d: %w", session.last, err)
		return result, session.failure
	}
	var center *[2]int32
	if centered {
		center = &[2]int32{x, z}
	}
	world, err := session.world.Map(context.Background(), dimension, center)
	if err != nil {
		return result, err
	}
	return liveWorldResponse{World: world, Sequence: session.last, Pending: count == batch, Status: manifest.Status}, nil
}

func (d *Desktop) CloseWorldMap() {
	d.liveWorld.mu.Lock()
	defer d.liveWorld.mu.Unlock()
	if d.liveWorld.session != nil {
		_ = d.liveWorld.session.cursor.Close()
		d.liveWorld.session = nil
	}
}
