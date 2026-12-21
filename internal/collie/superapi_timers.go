package collie

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Scheduled timer APIs (`GET/POST /api/super/timers`, `PATCH /api/super/timers/{id}`, `POST /api/super/timers/{id}/delete`, `POST /api/super/timers/{id}/run`).

func (s *Server) superTimers(w http.ResponseWriter, r *http.Request) {
	sp := s.sup
	now := sp.now()
	sp.mu.Lock()
	sorted := sortedTimers(sp.st.Timers)
	all := make([]*Timer, len(sorted))
	for i, t := range sorted {
		all[i] = cloneTimer(t)
	}
	builtinTimers := sp.builtinTimersSnapshotLocked(now)
	routineRuns := sp.routineRunsSnapshotLocked()
	sp.mu.Unlock()

	q := r.URL.Query()
	endedOnly := q.Get("ended_only") == "1" || q.Get("ended_only") == "true"
	rawEndedLimit := strings.TrimSpace(q.Get("ended_limit"))
	if !endedOnly && rawEndedLimit == "" {
		writeJSONETag(w, r, map[string]any{
			"timers":         all,
			"builtin_timers": builtinTimers,
			"routine_runs":   routineRuns,
		})
		return
	}

	active := make([]*Timer, 0, len(all))
	ended := make([]*Timer, 0, len(all))
	for _, t := range all {
		if t.Enabled {
			active = append(active, t)
		} else {
			ended = append(ended, t)
		}
	}
	endedLimit := 40
	if rawEndedLimit != "" {
		if n, err := strconv.Atoi(rawEndedLimit); err == nil && n >= 0 {
			endedLimit = n
		}
	}
	if endedLimit > 200 {
		endedLimit = 200
	}
	endedOffset, _ := strconv.Atoi(strings.TrimSpace(q.Get("ended_offset")))
	if endedOffset < 0 {
		endedOffset = 0
	}
	if endedOffset > len(ended) {
		endedOffset = len(ended)
	}
	endedEnd := endedOffset + endedLimit
	if endedEnd > len(ended) {
		endedEnd = len(ended)
	}
	endedSlice := ended[endedOffset:endedEnd]
	hasMore := endedEnd < len(ended)

	if endedOnly {
		writeJSONETag(w, r, map[string]any{
			"ended":          endedSlice,
			"active_count":   len(active),
			"ended_count":    len(ended),
			"ended_offset":   endedOffset,
			"ended_limit":    endedLimit,
			"ended_has_more": hasMore,
		})
		return
	}
	combined := make([]*Timer, 0, len(active)+len(endedSlice))
	combined = append(combined, active...)
	combined = append(combined, endedSlice...)
	writeJSONETag(w, r, map[string]any{
		"timers":         combined,
		"builtin_timers": builtinTimers,
		"active_count":   len(active),
		"ended_count":    len(ended),
		"ended_has_more": hasMore,
		"routine_runs":   routineRuns,
	})
}

func sortedTimers(ts []*Timer) []*Timer {
	out := slices.Clone(ts)
	endAt := func(t *Timer) time.Time {
		if t.LastRun != nil && !t.LastRun.IsZero() {
			return *t.LastRun
		}
		return t.NextRun
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Enabled != b.Enabled {
			return a.Enabled
		}
		if a.Enabled {
			if a.NextRun.IsZero() != b.NextRun.IsZero() {
				return !a.NextRun.IsZero()
			}
			if !a.NextRun.Equal(b.NextRun) {
				return a.NextRun.Before(b.NextRun)
			}
			return idNum(a.ID) < idNum(b.ID)
		}
		ta, tb := endAt(a), endAt(b)
		if ta.IsZero() != tb.IsZero() {
			return !ta.IsZero()
		}
		if !ta.Equal(tb) {
			return ta.After(tb)
		}
		return idNum(a.ID) > idNum(b.ID)
	})
	return out
}

func (s *Server) superAddTimer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Spec     string `json:"spec"`
		Text     string `json:"text"`
		Thread   string `json:"thread"`
		Target   string `json:"target"`
		Topic    string `json:"topic"`
		Owner    string `json:"owner"`
		CheckCmd string `json:"check_cmd"`
	}
	if !decode(w, r, &body) {
		return
	}
	checkCmd := strings.TrimSpace(body.CheckCmd)
	if checkCmd != "" {
		master, _ := s.identity(r)
		if !master {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"code":  "local_cli_required",
				"error": "check_cmd requires the local Hub token (local CLI only)",
			})
			return
		}
		if len(checkCmd) > timerCheckCmdMaxBytes {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": fmt.Sprintf("check_cmd exceeds %d bytes", timerCheckCmdMaxBytes),
			})
			return
		}
	}
	topic, err := normalizeTopicInput(body.Topic)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	next, err := parseSpec(body.Spec, time.Now())
	if err != nil || strings.TrimSpace(body.Text) == "" {
		msg := "text is required"
		if err != nil {
			msg = err.Error()
		}
		writeJSON(w, 400, map[string]any{"error": msg})
		return
	}
	if body.Thread == "" {
		body.Thread = mainThread
	}
	sp := s.sup
	sp.mu.Lock()
	if topic == "" && (body.Owner == "" || isRouterCreatedBy(body.Owner)) {
		topic = sp.captureActiveTurnTopicLocked(body.Thread)
	}
	t := &Timer{ID: sp.st.nextID("m"), Spec: strings.TrimSpace(body.Spec), Thread: body.Thread, Target: body.Target,
		Topic: topic, Text: body.Text, CheckCmd: checkCmd, NextRun: next, Enabled: true, Owner: body.Owner}
	sp.st.Timers = append(sp.st.Timers, t)
	if isActiveOneShotTimer(t) && normalizeThreadID(t.Thread) == mainThread && t.Topic != "" {
		sp.reviveClosedTopicLocked(t.Topic, "", "", true)
	}
	sp.changedLocked()
	view := cloneTimer(t)
	sp.mu.Unlock()
	writeJSON(w, 200, view)
}

func (s *Server) superUpdateTimer(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "timer id is required"})
		return
	}
	if isBuiltinTimerID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cannot update built-in timer"})
		return
	}
	var body struct {
		Spec     *string `json:"spec"`
		Text     *string `json:"text"`
		Thread   *string `json:"thread"`
		Target   *string `json:"target"`
		Topic    *string `json:"topic"`
		CheckCmd *string `json:"check_cmd"`
		Enabled  *bool   `json:"enabled"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Spec == nil && body.Text == nil && body.Thread == nil && body.Target == nil &&
		body.Topic == nil && body.CheckCmd == nil && body.Enabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "at least one field to update is required"})
		return
	}
	var checkCmd string
	if body.CheckCmd != nil {
		master, _ := s.identity(r)
		if !master {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"code":  "local_cli_required",
				"error": "check_cmd requires the local Hub token (local CLI only)",
			})
			return
		}
		checkCmd = strings.TrimSpace(*body.CheckCmd)
		if len(checkCmd) > timerCheckCmdMaxBytes {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": fmt.Sprintf("check_cmd exceeds %d bytes", timerCheckCmdMaxBytes),
			})
			return
		}
	}
	var (
		spec   string
		next   time.Time
		text   string
		topic  string
		thread string
		target string
	)
	sp := s.sup
	now := sp.now()
	if body.Spec != nil {
		spec = strings.TrimSpace(*body.Spec)
		var err error
		next, err = parseSpec(spec, now)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	if body.Text != nil {
		text = strings.TrimSpace(*body.Text)
		if text == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "text cannot be empty"})
			return
		}
	}
	if body.Topic != nil {
		var err error
		topic, err = normalizeTopicInput(*body.Topic)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	if body.Thread != nil {
		thread = strings.TrimSpace(*body.Thread)
		if thread == "" {
			thread = mainThread
		}
	}
	if body.Target != nil {
		target = strings.TrimSpace(*body.Target)
	}

	sp.mu.Lock()
	t := sp.findTimerLocked(id)
	if t == nil {
		sp.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no timer " + id})
		return
	}
	if body.Spec != nil {
		t.Spec = spec
		t.NextRun = next
	}
	if body.Text != nil {
		t.Text = text
	}
	if body.Thread != nil {
		t.Thread = thread
	}
	if body.Target != nil {
		t.Target = target
	}
	if body.Topic != nil {
		t.Topic = topic
	}
	if body.CheckCmd != nil {
		t.CheckCmd = checkCmd
	}
	if body.Enabled != nil {
		t.Enabled = *body.Enabled
		if t.Enabled && body.Spec == nil && (t.NextRun.IsZero() || !t.NextRun.After(now)) {
			if recomputed, err := parseSpec(t.Spec, now); err == nil {
				t.NextRun = recomputed
			}
		}
	}
	if isActiveOneShotTimer(t) && normalizeThreadID(t.Thread) == mainThread && t.Topic != "" {
		sp.reviveClosedTopicLocked(t.Topic, "", "", true)
	}
	sp.changedLocked()
	view := cloneTimer(t)
	sp.mu.Unlock()
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) superDeleteTimer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if isBuiltinTimerID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cannot delete built-in timer"})
		return
	}
	sp := s.sup
	sp.mu.Lock()
	defer sp.mu.Unlock()
	for i, t := range sp.st.Timers {
		if t.ID == id {
			sp.st.Timers = append(sp.st.Timers[:i], sp.st.Timers[i+1:]...)
			sp.deletedTimers = append(sp.deletedTimers, id)
			sp.changedLocked()
			writeJSON(w, 200, map[string]any{"ok": true})
			return
		}
	}
	writeJSON(w, 404, map[string]any{"error": "no timer " + id})
}

func (s *Server) superRunTimer(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(r.PathValue("id"))
	kind, ok := resolveBuiltinRoutineKind(rawID)
	if !ok {
		if rawID == routineDream || rawID == builtinTimerID(routineDream) || rawID == "routine:"+routineDream {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "use POST /api/super/dream to run nightly dream"})
			return
		}
		s.sup.mu.Lock()
		known := s.sup.findTimerLocked(rawID) != nil
		s.sup.mu.Unlock()
		if known {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "manual run is only supported for built-in routines (morning_brief, weekly_review, stale_follow, proactive_checkin)"})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": fmt.Sprintf("unknown built-in routine %q", rawID)})
		return
	}

	var body struct {
		Force bool `json:"force"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body"})
			return
		}
	}
	if q := strings.TrimSpace(r.URL.Query().Get("force")); q == "1" || strings.EqualFold(q, "true") {
		body.Force = true
	}

	res, err := s.sup.RunBuiltinRoutine(kind, body.Force)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}
