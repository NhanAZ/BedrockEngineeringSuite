package bedrock

import (
	"bytes"
	"slices"
	"strings"
)

// liveLRU keeps keys only. The world owns the corresponding data.
type liveLRU[K comparable] struct {
	entries        map[K]*liveEntry[K]
	oldest, newest *liveEntry[K]
}

type liveEntry[K comparable] struct {
	key        K
	prev, next *liveEntry[K]
}

func (l *liveLRU[K]) remove(key K) {
	e := l.entries[key]
	if e == nil {
		return
	}
	if e.prev != nil {
		e.prev.next = e.next
	} else {
		l.oldest = e.next
	}
	if e.next != nil {
		e.next.prev = e.prev
	} else {
		l.newest = e.prev
	}
	delete(l.entries, key)
}

func (l *liveLRU[K]) touch(key K) {
	if l.newest != nil && l.newest.key == key {
		return
	}
	e := l.entries[key]
	l.remove(key)
	if l.entries == nil {
		l.entries = make(map[K]*liveEntry[K])
	}
	if e == nil {
		e = &liveEntry[K]{key: key}
	}
	e.prev, e.next = l.newest, nil
	if l.newest != nil {
		l.newest.next = e
	} else {
		l.oldest = e
	}
	l.newest = e
	l.entries[key] = e
}

type liveLimits struct {
	sectionLimit, layerLimit, blobLimit, blobByteLimit, tombstoneLimit int
	sections, evicted                                                  liveLRU[sectionKey]
	blobs                                                              liveLRU[cacheKey]
	blobBytes                                                          int
	sectionEvictions, blobEvictions, forgotten, issues                 uint64
}

func newLiveLimits() *liveLimits {
	return &liveLimits{sectionLimit: 512, layerLimit: 512, blobLimit: 1024,
		blobByteLimit: 16 << 20, tombstoneLimit: 1024}
}

func (w *World) evictLiveSection(except *sectionKey) bool {
	for e := w.live.sections.oldest; e != nil; e = e.next {
		if except != nil && e.key == *except {
			continue
		}
		key := e.key
		s := w.sections[key]
		w.live.sections.remove(key)
		if s == nil {
			return false
		}
		w.layers -= len(s.Layers)
		delete(w.sections, key)
		if i := slices.Index(w.order, s); i >= 0 {
			w.order = slices.Delete(w.order, i, i+1)
		}
		w.live.sectionEvictions++
		w.live.evicted.touch(key)
		if len(w.live.evicted.entries) > w.live.tombstoneLimit {
			w.live.evicted.remove(w.live.evicted.oldest.key)
			w.live.forgotten++
		}
		return true
	}
	return false
}

func (w *World) touchLiveSection(key sectionKey) {
	if w.live == nil {
		return
	}
	if w.live.sections.entries[key] == nil {
		for len(w.live.sections.entries) >= w.live.sectionLimit {
			if !w.evictLiveSection(nil) {
				break
			}
		}
	}
	w.live.sections.touch(key)
}

// storeLiveBlob bounds both entry count and bytes. Copying avoids retaining
// the backing packet buffer for a small cache entry.
func (w *World) storeLiveBlob(key cacheKey, data []byte, sequence uint64) bool {
	if len(data) > w.live.blobByteLimit {
		return false
	}
	for len(w.live.blobs.entries) >= w.live.blobLimit || w.live.blobBytes+len(data) > w.live.blobByteLimit {
		old := w.live.blobs.oldest
		if old == nil {
			return false
		}
		w.live.blobBytes -= len(w.cache[old.key].data)
		delete(w.cache, old.key)
		w.live.blobs.remove(old.key)
		w.live.blobEvictions++
	}
	w.cache[key] = cachedSection{data: bytes.Clone(data), sequence: sequence}
	w.live.blobBytes += len(data)
	w.live.blobs.touch(key)
	return true
}

func (w *World) liveIssue(in worldInput, reason string) {
	w.live.issues++
	if len(w.issues) >= 64 {
		w.issues = slices.Delete(w.issues, 0, 1)
	}
	if len(reason) > 512 {
		reason = strings.Clone(reason[:512])
	}
	w.issues = append(w.issues, worldIssue{in.sequence, reason})
}
