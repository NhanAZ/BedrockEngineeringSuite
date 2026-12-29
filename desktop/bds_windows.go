package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bds"
)

type BDSView struct {
	Builds    []bds.InstalledBuild `json:"builds"`
	Instances []bds.InstanceStatus `json:"instances"`
}

type BDSLog struct {
	Tail      string `json:"tail"`
	Truncated bool   `json:"truncated"`
}

// BDSOpen selects a trusted local management root. Switching roots requires
// stopping processes owned by this desktop first.
func (d *Desktop) BDSOpen(root string) (BDSView, error) {
	d.bdsMu.Lock()
	defer d.bdsMu.Unlock()
	if d.bdsClosed {
		return BDSView{}, errors.New("desktop is closing")
	}
	absolute, err := filepath.Abs(root)
	if err != nil || strings.TrimSpace(root) == "" {
		return BDSView{}, errors.New("choose a BDS management root")
	}
	if d.bdsManager != nil && strings.EqualFold(absolute, d.bdsRoot) {
		return d.bdsView()
	}
	next, err := bds.NewManager(absolute)
	if err != nil {
		return BDSView{}, err
	}
	view, err := bdsManagerView(next)
	if err != nil {
		return BDSView{}, err
	}
	if d.bdsManager != nil {
		if d.bdsManager.OwnsProcesses() {
			return BDSView{}, errors.New("stop the active BDS instance before changing roots")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err = d.bdsManager.Close(ctx)
		cancel()
		if err != nil {
			return BDSView{}, err
		}
	}
	d.bdsManager, d.bdsRoot = next, absolute
	return view, nil
}

func (d *Desktop) bdsView() (BDSView, error) {
	if d.bdsManager == nil || d.bdsClosed {
		return BDSView{}, errors.New("choose a BDS management root first")
	}
	return bdsManagerView(d.bdsManager)
}

func bdsManagerView(manager *bds.Manager) (BDSView, error) {
	builds, err := manager.ListBuilds()
	if err != nil {
		return BDSView{}, err
	}
	instances, err := manager.ListInstances()
	return BDSView{Builds: builds, Instances: instances}, err
}

func (d *Desktop) BDSList() (BDSView, error) {
	d.bdsMu.Lock()
	defer d.bdsMu.Unlock()
	return d.bdsView()
}

func (d *Desktop) BDSCreate(build, name string) (BDSView, error) {
	d.bdsMu.Lock()
	defer d.bdsMu.Unlock()
	if d.bdsManager == nil || d.bdsClosed {
		return BDSView{}, errors.New("choose a BDS management root first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := d.bdsManager.Create(ctx, build, name); err != nil {
		return BDSView{}, err
	}
	return d.bdsView()
}

func (d *Desktop) BDSStart(name string) (BDSView, error) {
	d.bdsMu.Lock()
	defer d.bdsMu.Unlock()
	if d.bdsManager == nil || d.bdsClosed {
		return BDSView{}, errors.New("choose a BDS management root first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := d.bdsManager.Start(ctx, name); err != nil {
		return BDSView{}, err
	}
	return d.bdsView()
}

func (d *Desktop) BDSStop(name string) (BDSView, error) {
	d.bdsMu.Lock()
	defer d.bdsMu.Unlock()
	if d.bdsManager == nil || d.bdsClosed {
		return BDSView{}, errors.New("choose a BDS management root first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := d.bdsManager.Stop(ctx, name); err != nil {
		return BDSView{}, err
	}
	return d.bdsView()
}

func (d *Desktop) BDSReadLog(name string) (BDSLog, error) {
	d.bdsMu.Lock()
	defer d.bdsMu.Unlock()
	if d.bdsManager == nil || d.bdsClosed {
		return BDSLog{}, errors.New("choose a BDS management root first")
	}
	data, truncated, err := d.bdsManager.LogTail(name, 64<<10)
	return BDSLog{Tail: string(data), Truncated: truncated}, err
}

func (d *Desktop) closeBDS() error {
	d.bdsMu.Lock()
	defer d.bdsMu.Unlock()
	d.bdsClosed = true
	if d.bdsManager == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := d.bdsManager.Close(ctx); err != nil {
		return fmt.Errorf("stop managed BDS instances: %w", err)
	}
	return nil
}
