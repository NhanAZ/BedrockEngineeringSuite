package worldsave

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"slices"
)

// Actor preserves a disk NBT compound and its source location. Positions are
// projected only when the corresponding tags have the expected types.
type Actor struct {
	SourceID      string      `json:"source_id"`
	KeySHA256     string      `json:"key_sha256"`
	Ordinal       int         `json:"ordinal"`
	Kind          string      `json:"kind"`
	Format        string      `json:"format"`
	Status        string      `json:"status"`
	Chunk         *Address    `json:"chunk,omitempty"`
	UniqueID      *int64      `json:"unique_id,string,omitempty"`
	Identifier    string      `json:"identifier,omitempty"`
	Position      *[3]float64 `json:"position,omitempty"`
	BlockPosition *[3]int32   `json:"block_position,omitempty"`
	NBT           []byte      `json:"nbt"`
}

type ActorReport struct {
	Read          ReadReport    `json:"read"`
	Entities      uint64        `json:"entities"`
	BlockEntities uint64        `json:"block_entities"`
	Unresolved    uint64        `json:"unresolved"`
	Issues        []RecordIssue `json:"issues"`
	OmittedIssues uint64        `json:"omitted_issues"`
}

type actorReference struct {
	address   Address
	keyHash   string
	ambiguous bool
}

func keyHash(key []byte) string { sum := sha256.Sum256(key); return hex.EncodeToString(sum[:]) }

// MapActors joins actor-prefix records to their chunk digests and reads legacy
// entity and block-entity streams. Unrecognised NBT remains in the raw compound.
func MapActors(ctx context.Context, source string, visit func(Actor) error) (report ActorReport, err error) {
	report.Issues = []RecordIssue{}
	issue := func(reason, hash string) {
		if len(report.Issues) >= 256 {
			report.OmittedIssues++
			return
		}
		report.Issues = append(report.Issues, RecordIssue{Reason: reason, KeySHA256: hash})
	}
	emit := func(a Actor) error {
		if report.Entities+report.BlockEntities >= 65536 {
			return errors.New("actor limit exceeded")
		}
		if a.Kind == "entity" {
			report.Entities++
		} else {
			report.BlockEntities++
		}
		if a.Status != "recorded" {
			report.Unresolved++
		}
		if visit != nil {
			return visit(a)
		}
		return nil
	}
	actors := map[int64]Record{}
	refs := map[int64]actorReference{}
	var actorBytes int64
	report.Read, err = Read(ctx, source, nil, func(r Record) error {
		switch r.Type {
		case "actor":
			if len(actors) >= 65536 || actorBytes+int64(len(r.Value)) > 64<<20 {
				return errors.New("actor index limit exceeded")
			}
			id := int64(binary.LittleEndian.Uint64(r.Key[len("actorprefix"):])) // #nosec G115 -- Preserve the signed actor ID bits.
			actors[id] = r
			actorBytes += int64(len(r.Value))
		case "actor_digest":
			hash := keyHash(r.Key)
			if len(r.Value)%8 != 0 {
				issue("invalid_actor_digest", hash)
				return nil
			}
			for pos := 0; pos < len(r.Value); pos += 8 {
				id := int64(binary.LittleEndian.Uint64(r.Value[pos:])) // #nosec G115 -- Preserve the signed actor ID bits.
				if ref, ok := refs[id]; ok {
					ref.ambiguous = true
					refs[id] = ref
					issue("duplicate_actor_reference", hash)
				} else {
					if len(refs) >= 65536 {
						return errors.New("actor reference limit exceeded")
					}
					refs[id] = actorReference{address: *r.Address, keyHash: hash}
				}
			}
		case "legacy_entities", "block_entities":
			hash := keyHash(r.Key)
			kind := "entity"
			if r.Type == "block_entities" {
				kind = "block_entity"
			}
			for pos, ordinal := 0, 0; pos < len(r.Value); ordinal++ {
				a, n, err := actorCompound(r.Value[pos:], kind)
				if err != nil {
					issue("invalid_actor_nbt", hash)
					break
				}
				a.SourceID, a.KeySHA256, a.Ordinal, a.Kind, a.Format, a.Chunk = r.SourceID, hash, ordinal, kind, r.Type, r.Address
				checkActor(&a)
				if a.Status != "recorded" {
					issue(a.Status, hash)
				}
				if err := emit(a); err != nil {
					return err
				}
				pos += n
			}
		}
		return nil
	})
	if err != nil {
		return report, err
	}
	ids := make([]int64, 0, len(actors))
	for id := range actors {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		r := actors[id]
		hash := keyHash(r.Key)
		a, n, err := actorCompound(r.Value, "entity")
		if err != nil || n != len(r.Value) {
			issue("invalid_actor_nbt", hash)
			continue
		}
		a.SourceID, a.KeySHA256, a.Kind, a.Format = r.SourceID, hash, "entity", "actor_prefix"
		ref, ok := refs[id]
		if ok && !ref.ambiguous {
			a.Chunk = &ref.address
		}
		if a.UniqueID == nil || *a.UniqueID != id {
			a.Status = "actor_id_mismatch"
		}
		checkActor(&a)
		if !ok {
			a.Status = "unreferenced_actor"
		} else if ref.ambiguous {
			a.Status = "ambiguous_actor_reference"
		}
		if a.Status != "recorded" {
			issue(a.Status, hash)
		}
		if err := emit(a); err != nil {
			return report, err
		}
	}
	refIDs := make([]int64, 0, len(refs))
	for id := range refs {
		refIDs = append(refIDs, id)
	}
	slices.Sort(refIDs)
	for _, id := range refIDs {
		if _, ok := actors[id]; !ok {
			issue("missing_actor_record", refs[id].keyHash)
		}
	}
	return report, nil
}

// actorCompound validates one bounded compound and projects only known tags.
func actorCompound(data []byte, kind string) (a Actor, used int, err error) {
	d := diskTags{data: data[:min(len(data), 1<<20)]}
	b, err := d.take(1)
	if err != nil || b[0] != 10 {
		return a, 0, errors.New("invalid actor compound")
	}
	if _, err := d.text(); err != nil {
		return a, 0, err
	}
	seen := map[string]bool{}
	coords := [3]int32{}
	found := [3]bool{}
	for {
		b, err = d.take(1)
		if err != nil {
			return a, 0, err
		}
		tag := b[0]
		if tag == 0 {
			break
		}
		name, err := d.text()
		if err != nil {
			return a, 0, err
		}
		if seen[name] {
			return a, 0, errors.New("duplicate actor tag")
		}
		seen[name] = true
		start := d.pos
		if err := d.value(tag, 1); err != nil {
			return a, 0, err
		}
		v := d.data[start:d.pos]
		switch {
		case ((kind == "entity" && name == "identifier") || (kind == "block_entity" && name == "id")) && tag == 8:
			t := diskTags{data: v}
			a.Identifier, _ = t.text()
		case name == "UniqueID" && tag == 4:
			id := int64(binary.LittleEndian.Uint64(v)) // #nosec G115 -- Preserve signed NBT bits.
			a.UniqueID = &id
		case name == "Pos" && tag == 9 && len(v) == 17 && v[0] == 5 && binary.LittleEndian.Uint32(v[1:]) == 3:
			var p [3]float64
			valid := true
			for i := range p {
				p[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(v[5+i*4:])))
				if math.IsNaN(p[i]) || math.IsInf(p[i], 0) {
					valid = false
				}
			}
			if valid {
				a.Position = &p
			}
		case (name == "x" || name == "y" || name == "z") && tag == 3:
			i := 0
			if name == "y" {
				i = 1
			} else if name == "z" {
				i = 2
			}
			coords[i] = int32(binary.LittleEndian.Uint32(v))
			found[i] = true // #nosec G115 -- Preserve signed NBT bits.
		}
	}
	if found[0] && found[1] && found[2] {
		a.BlockPosition = &coords
	}
	a.NBT = bytes.Clone(d.data[:d.pos])
	a.Status = "recorded"
	return a, d.pos, nil
}

func checkActor(a *Actor) {
	if a.Identifier == "" {
		a.Status = "missing_actor_identifier"
		return
	}
	if a.Kind == "block_entity" {
		if a.BlockPosition == nil {
			a.Status = "missing_block_position"
			return
		}
		if a.Chunk != nil && (a.BlockPosition[0]>>4 != a.Chunk.X || a.BlockPosition[2]>>4 != a.Chunk.Z) {
			a.Status = "actor_outside_chunk"
		}
		return
	}
	if a.Position == nil {
		a.Status = "missing_entity_position"
		return
	}
	if a.UniqueID == nil {
		a.Status = "missing_actor_id"
		return
	}
	if a.Chunk != nil {
		x, z := (*a.Position)[0], (*a.Position)[2]
		if x < float64(a.Chunk.X)*16 || x >= float64(a.Chunk.X)*16+16 || z < float64(a.Chunk.Z)*16 || z >= float64(a.Chunk.Z)*16+16 {
			a.Status = "actor_outside_chunk"
		}
	}
}
