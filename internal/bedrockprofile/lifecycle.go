package bedrockprofile

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const stateSchema = "bedrock-engineering-suite.runtime-state.v1"

// InstalledRuntime describes a verified installation, including inactive ones.
type InstalledRuntime struct {
	Manifest     Manifest
	ManifestPath string
}

// RuntimeInventory describes verified installations and their profile selections.
type RuntimeInventory struct {
	Catalog  Catalog
	Runtimes []InstalledRuntime
	Previous map[string]string
}

func InspectInstalledRuntimes(root string, key ed25519.PublicKey) (RuntimeInventory, error) {
	var inventory RuntimeInventory
	records, err := ListRuntimes(root, key)
	if err != nil {
		return inventory, err
	}
	state, err := readRuntimeState(root)
	if err != nil {
		return inventory, err
	}
	catalog, _, err := catalogForState(records, state)
	if err != nil {
		return inventory, err
	}
	return RuntimeInventory{Catalog: catalog, Runtimes: records, Previous: state.Previous}, nil
}

type runtimeState struct {
	Schema   string            `json:"schema"`
	Active   map[string]string `json:"active"`
	Previous map[string]string `json:"previous"`
}

// ListRuntimes verifies every installed runtime without choosing an active one.
func ListRuntimes(root string, key ed25519.PublicKey) ([]InstalledRuntime, error) {
	if root == "" || len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("runtime root and publisher key are required")
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []InstalledRuntime
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".stage-") || strings.HasPrefix(entry.Name(), ".trash-") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		var manifestPath string
		for _, file := range files {
			if strings.HasSuffix(file.Name(), ".sig") {
				if manifestPath != "" {
					return nil, fmt.Errorf("multiple manifests in runtime %q", entry.Name())
				}
				manifestPath = filepath.Join(dir, strings.TrimSuffix(file.Name(), ".sig"))
			}
		}
		if manifestPath == "" {
			return nil, fmt.Errorf("missing manifest in runtime %q", entry.Name())
		}
		m, err := verifyManifestMetadata(manifestPath, key)
		if err != nil {
			return nil, fmt.Errorf("runtime %q: %w", entry.Name(), err)
		}
		if m.Runtime.ID != entry.Name() {
			return nil, fmt.Errorf("runtime directory %q does not match its manifest", entry.Name())
		}
		a, err := platformArtifact(m.Runtime)
		if err != nil {
			return nil, err
		}
		if err := verifyArtifact(filepath.Join(dir, a.File), a, m.SourceRevision); err != nil {
			return nil, fmt.Errorf("runtime %q: %w", entry.Name(), err)
		}
		records = append(records, InstalledRuntime{Manifest: m, ManifestPath: manifestPath})
	}
	return records, nil
}

func readRuntimeState(root string) (runtimeState, error) {
	s := runtimeState{Schema: stateSchema, Active: map[string]string{}, Previous: map[string]string{}}
	data, err := readSmallFile(filepath.Join(root, "runtime-state.json"), 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	s = runtimeState{}
	if err := checkJSONKeys(json.NewDecoder(bytes.NewReader(data)), 0); err != nil {
		return s, fmt.Errorf("invalid runtime state: %w", err)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return s, fmt.Errorf("decode runtime state: %w", err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return s, fmt.Errorf("trailing runtime state data")
	}
	if s.Schema != stateSchema || s.Active == nil || s.Previous == nil {
		return s, fmt.Errorf("invalid runtime state schema")
	}
	for _, entries := range []map[string]string{s.Active, s.Previous} {
		for profile, runtime := range entries {
			if !idPattern.MatchString(profile) || !idPattern.MatchString(runtime) {
				return s, fmt.Errorf("invalid runtime state entry")
			}
		}
	}
	return s, nil
}

func writeRuntimeState(root string, s runtimeState) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(root, ".state-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, filepath.Join(root, "runtime-state.json"))
}

// catalogForState selects the pinned runtime for each profile. An unrecorded
// profile is usable only when exactly one installed runtime supplies it.
func catalogForState(records []InstalledRuntime, s runtimeState) (Catalog, map[string]string, error) {
	c := Catalog{Schema: Schema}
	paths := map[string]string{}
	type candidate struct {
		profile Profile
		runtime string
	}
	candidates := map[string][]candidate{}
	for _, record := range records {
		m := record.Manifest
		paths[m.Runtime.ID] = record.ManifestPath
		c.Runtimes = append(c.Runtimes, m.Runtime)
		for _, p := range m.Profiles {
			candidates[p.ID] = append(candidates[p.ID], candidate{p, m.Runtime.ID})
		}
	}
	for profile, runtime := range s.Active {
		found := false
		for _, candidate := range candidates[profile] {
			found = found || candidate.runtime == runtime
		}
		if !found {
			return c, paths, fmt.Errorf("active runtime %q for profile %q is missing", runtime, profile)
		}
	}
	for _, choices := range candidates {
		if len(choices) > 1 {
			active := s.Active[choices[0].profile.ID]
			if active == "" {
				return c, paths, fmt.Errorf("profile %q needs an explicit runtime selection", choices[0].profile.ID)
			}
			for _, choice := range choices {
				if choice.runtime == active {
					c.Profiles = append(c.Profiles, choice.profile)
					break
				}
			}
		} else {
			c.Profiles = append(c.Profiles, choices[0].profile)
		}
	}
	// Map iteration must not affect the order presented to callers.
	sortProfiles(c.Profiles)
	if len(c.Runtimes) != 0 {
		if err := c.Validate(); err != nil {
			return c, paths, err
		}
	}
	return c, paths, nil
}

func sortProfiles(profiles []Profile) {
	slices.SortFunc(profiles, func(a, b Profile) int { return strings.Compare(a.ID, b.ID) })
}

// preserveSelections records existing implicit choices before an update is
// published, so installing a new build cannot change an active profile.
func preserveSelections(root string, key ed25519.PublicKey) error {
	records, err := ListRuntimes(root, key)
	if err != nil {
		return err
	}
	s, err := readRuntimeState(root)
	if err != nil {
		return err
	}
	c, _, err := catalogForState(records, s)
	if err != nil {
		return err
	}
	for _, p := range c.Profiles {
		s.Active[p.ID] = p.RuntimeID
	}
	if len(c.Profiles) == 0 {
		return nil
	}
	return writeRuntimeState(root, s)
}

// ActivateRuntime explicitly selects a verified installed build for a profile.
func ActivateRuntime(root, profileID, runtimeID string, key ed25519.PublicKey) error {
	unlock, err := lockRuntimeRoot(root)
	if err != nil {
		return err
	}
	defer unlock()
	return activateLocked(root, profileID, runtimeID, key)
}

func activateLocked(root, profileID, runtimeID string, key ed25519.PublicKey) error {
	records, err := ListRuntimes(root, key)
	if err != nil {
		return err
	}
	s, err := readRuntimeState(root)
	if err != nil {
		return err
	}
	c, _, err := catalogForState(records, s)
	if err != nil {
		return err
	}
	valid := false
	for _, record := range records {
		if record.Manifest.Runtime.ID != runtimeID {
			continue
		}
		for _, p := range record.Manifest.Profiles {
			valid = valid || p.ID == profileID && p.Support != Archived
		}
	}
	if !valid {
		return fmt.Errorf("no supported profile %q in runtime %q", profileID, runtimeID)
	}
	old := s.Active[profileID]
	if old == "" {
		for _, p := range c.Profiles {
			if p.ID == profileID {
				old = p.RuntimeID
			}
		}
	}
	if old == runtimeID {
		return nil
	}
	if old != "" {
		s.Previous[profileID] = old
	}
	s.Active[profileID] = runtimeID
	return writeRuntimeState(root, s)
}

// RollbackRuntime returns a profile to its previous verified build.
func RollbackRuntime(root, profileID string, key ed25519.PublicKey) error {
	unlock, err := lockRuntimeRoot(root)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := readRuntimeState(root)
	if err != nil {
		return err
	}
	previous := s.Previous[profileID]
	if previous == "" {
		return fmt.Errorf("profile %q has no previous runtime", profileID)
	}
	return activateLocked(root, profileID, previous, key)
}

// UpdateRuntime installs and verifies a build before explicitly activating it.
func UpdateRuntime(ctx context.Context, root, address, profileID string, key ed25519.PublicKey, client *http.Client) (Resolved, error) {
	installed, err := Install(ctx, root, address, profileID, key, client)
	if err != nil {
		return Resolved{}, err
	}
	if err := ActivateRuntime(root, installed.Profile.ID, installed.Runtime.ID, key); err != nil {
		return Resolved{}, err
	}
	return installed, nil
}

// RemoveRuntime removes an explicitly selected installation. An active
// profile with another installed build must be switched first.
func RemoveRuntime(root, runtimeID string, key ed25519.PublicKey) error {
	if !idPattern.MatchString(runtimeID) {
		return fmt.Errorf("invalid runtime ID")
	}
	unlock, err := lockRuntimeRoot(root)
	if err != nil {
		return err
	}
	defer unlock()
	records, err := ListRuntimes(root, key)
	if err != nil {
		return err
	}
	s, err := readRuntimeState(root)
	if err != nil {
		return err
	}
	oldState := runtimeState{Schema: s.Schema, Active: maps.Clone(s.Active), Previous: maps.Clone(s.Previous)}
	c, _, err := catalogForState(records, s)
	if err != nil {
		return err
	}
	var target string
	for _, record := range records {
		if record.Manifest.Runtime.ID == runtimeID {
			target = filepath.Dir(record.ManifestPath)
			break
		}
	}
	if target == "" {
		return fmt.Errorf("runtime %q is not installed", runtimeID)
	}
	for _, p := range c.Profiles {
		if p.RuntimeID != runtimeID {
			continue
		}
		for _, record := range records {
			if record.Manifest.Runtime.ID == runtimeID {
				continue
			}
			for _, other := range record.Manifest.Profiles {
				if other.ID == p.ID {
					return fmt.Errorf("profile %q has another build; activate it before removing %q", p.ID, runtimeID)
				}
			}
		}
		delete(s.Active, p.ID)
	}
	for profile, previous := range s.Previous {
		if previous == runtimeID {
			delete(s.Previous, profile)
		}
	}
	// Publish the state first so a crash cannot leave it pointing at a
	// directory that has already been moved.
	trash, err := os.MkdirTemp(root, ".trash-")
	if err != nil {
		return err
	}
	if err := os.Remove(trash); err != nil {
		return err
	}
	if err := writeRuntimeState(root, s); err != nil {
		return err
	}
	if err := os.Rename(target, trash); err != nil {
		if restoreErr := writeRuntimeState(root, oldState); restoreErr != nil {
			return fmt.Errorf("remove runtime: %w; restore state: %w", err, restoreErr)
		}
		return err
	}
	if err := os.RemoveAll(trash); err != nil {
		return fmt.Errorf("remove runtime contents at %s: %w", trash, err)
	}
	return nil
}
