package collie

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type routerLatency struct {
	Trigger   string    `json:"trigger_id"`
	Stage     string    `json:"stage"`
	Enqueued  time.Time `json:"enqueued_at"`
	Delivered time.Time `json:"delivered_at"`
	MidTurn   bool      `json:"mid_turn"`
	QueueMS   int64     `json:"queue_ms"`
	ProcessMS *int64    `json:"dispatch_to_first_reply_ms,omitempty"`
	TotalMS   *int64    `json:"enqueue_to_first_reply_ms,omitempty"`
}

func (sp *Super) recordRouterDispatchLocked(list []*Trigger, now time.Time, midTurn bool) {
	for _, t := range list {
		if routerTriggerPriority(t) != routerTriggerPrioHumanMain || t.ID == "" || t.At.IsZero() || now.Before(t.At) || sp.routerLatency[t.ID].Trigger != "" {
			continue
		}
		if sp.routerLatency == nil {
			sp.routerLatency = make(map[string]routerLatency)
		}
		sample := routerLatency{Trigger: t.ID, Stage: "delivered", Enqueued: t.At, Delivered: now, MidTurn: midTurn, QueueMS: now.Sub(t.At).Milliseconds()}
		sp.routerLatency[t.ID] = sample
		sp.logRouterLatencyLocked(sample)
	}
}

// accountRouterReplyLocked attributes only this outbound reply, not other
// timeline entries that the turn classifier may already consider answered.
func (sp *Super) accountRouterReplyLocked(reply *Entry, explicit *Trigger) {
	if len(sp.routerLatency) == 0 || (explicit != nil && explicit.Source != "chat") ||
		strings.HasPrefix(reply.SourceLabel, "系统 · ") || strings.HasPrefix(reply.SourceLabel, "System · ") {
		return
	}
	after := make(map[string]int64, len(sp.routerTurnTriggers))
	beforeReply := idNum(reply.ID) - 1
	for _, id := range sp.routerTurnTriggers {
		after[id] = max(sp.routerTurnDeliverAfter[id], beforeReply)
	}
	answered, _ := sp.classifyChatTriggersLocked(sp.routerTurnTriggers, sp.routerAskedAt, after)
	if explicit != nil {
		origin := chatTriggerEntryID(explicit)
		answered = slices.DeleteFunc(answered, func(t *Trigger) bool {
			return t.ID != explicit.ID && (origin == "" || chatTriggerEntryID(t) != origin)
		})
	}
	at := reply.At
	for _, t := range answered {
		sample, ok := sp.routerLatency[t.ID]
		if !ok || at.Before(sample.Delivered) {
			continue
		}
		delete(sp.routerLatency, t.ID)
		sample.Stage = "first_reply"
		process, total := at.Sub(sample.Delivered).Milliseconds(), at.Sub(sample.Enqueued).Milliseconds()
		sample.ProcessMS, sample.TotalMS = &process, &total
		sp.logRouterLatencyLocked(sample)
	}
}

// One writer per running Hub. Stop accepting samples before draining the queue.
func (sp *Super) startRouterLatencyLog() func() {
	queue, done := make(chan routerLatency, 256), make(chan struct{})
	sp.mu.Lock()
	sp.routerLatencyLog = queue
	sp.mu.Unlock()
	go func() {
		defer close(done)
		for sample := range queue {
			appendRouterLatency(sp.dir, sample)
		}
	}()
	return func() {
		sp.mu.Lock()
		sp.routerLatencyLog = nil
		close(queue)
		sp.mu.Unlock()
		<-done
	}
}

func (sp *Super) logRouterLatencyLocked(sample routerLatency) {
	select {
	case sp.routerLatencyLog <- sample:
	default: // Disabled or backlogged. Never block dispatch on telemetry.
	}
}

const routerLatencyLimit = 4 << 20

func appendRouterLatency(dir string, sample routerLatency) {
	data, err := json.Marshal(sample)
	cache := filepath.Join(dir, "cache")
	if err != nil || len(data) >= routerLatencyLimit || os.MkdirAll(cache, 0o700) != nil {
		return
	}
	path := filepath.Join(cache, "router-latency.jsonl")
	if fi, err := os.Stat(path); err == nil && fi.Size()+int64(len(data)+1) > routerLatencyLimit && os.Rename(path, path+".1") != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err == nil {
		defer f.Close()
		_, _ = f.Write(append(data, '\n'))
	}
}
