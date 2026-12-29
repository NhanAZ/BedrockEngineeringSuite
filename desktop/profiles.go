package main

import (
	"context"
	"crypto/ed25519"
	"fmt"
	goruntime "runtime"

	"github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile"
)

type BedrockProfile struct {
	ID, GameVersion, Channel, Support, RuntimeID string
	Protocol                                     int32
	Installed, Bundled                           bool
}

type BedrockProfileList struct {
	Profiles    []BedrockProfile
	Runtimes    []BedrockRuntime
	CanDownload bool
	Warning     string
}

type BedrockRuntime struct {
	ID, SourceRevision string
	Profiles           []BedrockRuntimeProfile
}

type BedrockRuntimeProfile struct {
	ID                           string
	Active, Previous, Selectable bool
}

func profileView(p bedrockprofile.Profile, installed, bundled bool) BedrockProfile {
	return BedrockProfile{
		ID: p.ID, GameVersion: p.GameVersion, Channel: string(p.Channel), Support: string(p.Support),
		RuntimeID: p.RuntimeID, Protocol: p.Protocol, Installed: installed, Bundled: bundled,
	}
}

func (d *Desktop) BedrockProfiles() BedrockProfileList {
	bundled := bedrockprofile.BundledProfile()
	list := BedrockProfileList{Profiles: []BedrockProfile{profileView(bundled, true, true)}}
	key, err := bedrockprofile.PublisherKey()
	if err != nil {
		list.Warning = "This build has no configured runtime publisher key."
		return list
	}
	list.CanDownload = true
	root, err := bedrockprofile.RuntimeRoot()
	if err != nil {
		list.Warning = err.Error()
		return list
	}
	inventory, err := bedrockprofile.InspectInstalledRuntimes(root, key)
	if err != nil {
		list.Warning = err.Error()
		return list
	}
	active := map[string]string{}
	for _, p := range inventory.Catalog.Profiles {
		active[p.ID] = p.RuntimeID
		if p.ID == bundled.ID {
			list.Profiles[0] = profileView(p, true, false)
		} else {
			list.Profiles = append(list.Profiles, profileView(p, true, false))
		}
	}
	for _, record := range inventory.Runtimes {
		m := record.Manifest
		r := BedrockRuntime{ID: m.Runtime.ID, SourceRevision: m.SourceRevision}
		for _, p := range m.Profiles {
			r.Profiles = append(r.Profiles, BedrockRuntimeProfile{
				ID: p.ID, Active: active[p.ID] == r.ID, Previous: inventory.Previous[p.ID] == r.ID,
				Selectable: p.Support != bedrockprofile.Archived,
			})
		}
		list.Runtimes = append(list.Runtimes, r)
	}
	return list
}

func runtimeManager() (string, ed25519.PublicKey, error) {
	key, err := bedrockprofile.PublisherKey()
	if err != nil {
		return "", nil, err
	}
	root, err := bedrockprofile.RuntimeRoot()
	return root, key, err
}

// InspectBedrockManifest verifies metadata without downloading an executable.
func (d *Desktop) InspectBedrockManifest(address string) ([]BedrockProfile, error) {
	key, err := bedrockprofile.PublisherKey()
	if err != nil {
		return nil, err
	}
	m, err := bedrockprofile.InspectRemote(context.Background(), address, key, nil)
	if err != nil {
		return nil, err
	}
	for _, a := range m.Runtime.Artifacts {
		if a.OS == goruntime.GOOS && a.Arch == goruntime.GOARCH {
			profiles := make([]BedrockProfile, 0, len(m.Profiles))
			for _, p := range m.Profiles {
				profiles = append(profiles, profileView(p, false, false))
			}
			return profiles, nil
		}
	}
	return nil, fmt.Errorf("no runtime artifact for %s/%s", goruntime.GOOS, goruntime.GOARCH)
}

func (d *Desktop) InstallBedrockProfile(address, selection string) error {
	key, err := bedrockprofile.PublisherKey()
	if err != nil {
		return err
	}
	root, err := bedrockprofile.RuntimeRoot()
	if err != nil {
		return err
	}
	_, err = bedrockprofile.Install(context.Background(), root, address, selection, key, nil)
	return err
}

func (d *Desktop) UpdateBedrockProfile(address, selection string) error {
	root, key, err := runtimeManager()
	if err != nil {
		return err
	}
	_, err = bedrockprofile.UpdateRuntime(context.Background(), root, address, selection, key, nil)
	return err
}

func (d *Desktop) ActivateBedrockRuntime(profile, runtime string) error {
	root, key, err := runtimeManager()
	if err != nil {
		return err
	}
	return bedrockprofile.ActivateRuntime(root, profile, runtime, key)
}

func (d *Desktop) RollbackBedrockProfile(profile string) error {
	root, key, err := runtimeManager()
	if err != nil {
		return err
	}
	return bedrockprofile.RollbackRuntime(root, profile, key)
}

func (d *Desktop) RemoveBedrockRuntime(runtime string) error {
	root, key, err := runtimeManager()
	if err != nil {
		return err
	}
	return bedrockprofile.RemoveRuntime(root, runtime, key)
}
