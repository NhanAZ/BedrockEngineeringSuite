package main

import (
	"context"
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
	CanDownload bool
	Warning     string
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
	catalog, _, err := bedrockprofile.InstalledCatalog(root, key)
	if err != nil {
		list.Warning = err.Error()
		return list
	}
	for _, p := range catalog.Profiles {
		if p.ID != bundled.ID {
			list.Profiles = append(list.Profiles, profileView(p, true, false))
		}
	}
	return list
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
