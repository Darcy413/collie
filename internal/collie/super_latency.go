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
	var samples []routerLatency
	for _, t := range list {
		if routerTriggerPriority(t) != routerTriggerPrioHumanMain || t.ID == "" || t.At.IsZero() || now.Before(t.At) || sp.routerLatency[t.ID].Trigger != "" {
			continue
		}
		if sp.routerLatency == nil {
			sp.routerLatency = make(map[string]routerLatency)
		}
		sample := routerLatency{Trigger: t.ID, Stage: "delivered", Enqueued: t.At, Delivered: now, MidTurn: midTurn, QueueMS: now.Sub(t.At).Milliseconds()}
		sp.routerLatency[t.ID] = sample
		samples = append(samples, sample)
	}
	if len(samples) > 0 && sp.dir != "" {
		go appendRouterLatency(sp.dir, samples)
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
	var samples []routerLatency
	for _, t := range answered {
		sample, ok := sp.routerLatency[t.ID]
		if !ok || at.Before(sample.Delivered) {
			continue
		}
		delete(sp.routerLatency, t.ID)
		sample.Stage = "first_reply"
		process, total := at.Sub(sample.Delivered).Milliseconds(), at.Sub(sample.Enqueued).Milliseconds()
		sample.ProcessMS, sample.TotalMS = &process, &total
		samples = append(samples, sample)
	}
	if len(samples) > 0 && sp.dir != "" {
		go appendRouterLatency(sp.dir, samples)
	}
}

func appendRouterLatency(dir string, samples []routerLatency) {
	cache := filepath.Join(dir, "cache")
	if os.MkdirAll(cache, 0o700) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(cache, "router-latency.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, sample := range samples {
		if enc.Encode(sample) != nil {
			return
		}
	}
}
