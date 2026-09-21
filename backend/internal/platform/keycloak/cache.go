package keycloak

import (
	"sync"
	"time"
)

type cachedEntry struct {
	answer     any
	recordedAt time.Time
}

type answerCache struct {
	guard    sync.Mutex
	lifetime time.Duration
	entries  map[string]cachedEntry
}

func newAnswerCache(lifetime time.Duration) *answerCache {
	return &answerCache{lifetime: lifetime, entries: map[string]cachedEntry{}}
}

// Forget drops every remembered answer, so that the next question reaches Keycloak. The
// service calls this after it changes somebody's roles or site membership, which is what
// the Java service achieves with its cache eviction annotations.
func (cache *answerCache) Forget() {
	cache.guard.Lock()
	defer cache.guard.Unlock()

	cache.entries = map[string]cachedEntry{}
}

func cachedAnswer[Answer any](cache *answerCache, question string, ask func() Answer) Answer {
	cache.guard.Lock()
	entry, remembered := cache.entries[question]
	cache.guard.Unlock()

	if remembered && time.Since(entry.recordedAt) < cache.lifetime {
		if answer, sameShape := entry.answer.(Answer); sameShape {
			return answer
		}
	}

	answer := ask()

	cache.guard.Lock()
	cache.entries[question] = cachedEntry{answer: answer, recordedAt: time.Now()}
	cache.guard.Unlock()

	return answer
}

// Forget drops every remembered answer about people and sites.
func (directory *Directory) Forget() {
	directory.answers.Forget()
}
