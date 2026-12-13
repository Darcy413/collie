package collie

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func samplePluginMessageAction() LocalPluginMessageAction {
	return LocalPluginMessageAction{ID: "inspect", Title: "Inspect", TitleZH: "Localized label", Icon: "plug", Scope: "topic", Path: "/api/inspect"}
}

func TestLocalPluginMessageActionsValidation(t *testing.T) {
	t.Parallel()
	valid := samplePluginMessageAction()
	valid.Summary = true
	valid.TopicContext = false
	if err := validatePluginMessageActions([]LocalPluginMessageAction{valid}); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"topic", "message"} {
		for _, path := range []string{"/inspect", "/api/inspect-v2_1", "/A/0"} {
			action := samplePluginMessageAction()
			action.Scope, action.Path = scope, path
			if err := validatePluginMessageActions([]LocalPluginMessageAction{action}); err != nil {
				t.Errorf("valid %s action %s rejected: %v", scope, path, err)
			}
		}
	}
	for _, field := range []string{"id", "title", "title_zh", "icon", "scope", "path"} {
		cases := map[string][]string{
			"id":       {"", "1bad", "Upper", "has space", "bad.dot", strings.Repeat("a", 33)},
			"title":    {"", "   ", "line\nnext", "tab\tlabel", "delete\x7f", "line\u2028next", "line\u2029next", strings.Repeat("a", 49)},
			"title_zh": {"  ", "line\rnext", strings.Repeat("a", 49)},
			"icon":     {"unknown", "PLUG", "<svg>"},
			"scope":    {"", "all", "Topic"},
			"path":     {"", "/", "api/inspect", "//outside.example/inspect", "/api//inspect", "/api/", "/api/../inspect", "/api/./inspect", "/api/file.json", "/api/%2e%2e", "/api?value=1", "/api#part", "/api\\inspect", "/api:inspect", "/api;inspect", "/api inspect", "/api\ninspect", "/api/\u00e9", "https://outside.example/inspect", strings.Repeat("/a", 1025)},
		}
		for _, value := range cases[field] {
			t.Run(field+"/"+fmt.Sprintf("%q", value), func(t *testing.T) {
				action := samplePluginMessageAction()
				switch field {
				case "id":
					action.ID = value
				case "title":
					action.Title = value
				case "title_zh":
					action.TitleZH = value
				case "icon":
					action.Icon = value
				case "scope":
					action.Scope = value
				case "path":
					action.Path = value
				}
				if err := validatePluginMessageActions([]LocalPluginMessageAction{action}); err == nil {
					t.Fatal("invalid action accepted")
				}
			})
		}
	}
	for _, flag := range []string{"summary", "topic_context"} {
		for _, value := range []bool{true, false} {
			action := samplePluginMessageAction()
			action.Scope = "message"
			if flag == "summary" {
				action.Summary = value
			} else {
				action.TopicContext = value
			}
			if err := validatePluginMessageActions([]LocalPluginMessageAction{action}); (err != nil) != value {
				t.Errorf("message action with %s=%v: %v", flag, value, err)
			}
		}
	}
	if err := validatePluginMessageActions([]LocalPluginMessageAction{valid, valid}); err == nil {
		t.Fatal("duplicate IDs accepted")
	}
	actions := make([]LocalPluginMessageAction, 5)
	for i := range actions {
		actions[i] = samplePluginMessageAction()
		actions[i].ID = fmt.Sprintf("action-%d", i)
	}
	if err := validatePluginMessageActions(actions[:4]); err != nil {
		t.Fatal(err)
	}
	if err := validatePluginMessageActions(actions); err == nil {
		t.Fatal("five actions accepted")
	}
}

func TestLocalPluginMessageActionsDynamicSanitization(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		`[]`, `null`, `{}`, `true`, `"invalid"`, `[null]`, `[1]`,
		`[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api","summary":"yes"}]`,
		`[{"id":"inspect","title":"Inspect","scope":"topic","path":"//outside.example"}]`,
		`[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api","command":"run"}]`,
	} {
		var parsed statusCmdJSON
		if err := json.Unmarshal([]byte(`{"state":"running","message_actions":`+raw+`}`), &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed.State != "running" {
			t.Fatal("action data corrupted plugin state")
		}
		got := sanitizeDynamicPluginMessageActions(parsed.MessageActions)
		if got == nil || len(got) != 0 {
			t.Fatalf("invalid or empty override %s produced %#v", raw, got)
		}
	}
	valid := `[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api/inspect","summary":true,"topic_context":false}]`
	got := sanitizeDynamicPluginMessageActions(json.RawMessage(valid))
	if len(got) != 1 || !got[0].Summary || got[0].TopicContext {
		t.Fatalf("valid override lost flags: %+v", got)
	}
}

func TestLocalPluginMessageActionsManifestLoading(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	manifest := `{"schema_version":2,"id":"action-demo","name":"Action Demo","description":"A sample plugin.","kind":"service","version":"1.0.0","min_collie_version":"0.1.0","permissions":{"access":"read_only"},"message_actions":%s}`
	for _, tc := range []struct {
		actions string
		valid   bool
	}{
		{`[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api/inspect"}]`, true},
		{`[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api/inspect","unknown":true}]`, false},
		{`[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api/../inspect"}]`, false},
		{`[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api/inspect","summary":"yes"}]`, false},
		{`{}`, false},
	} {
		if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(fmt.Sprintf(manifest, tc.actions)), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := loadLocalPluginManifestFile(filepath.Join(dir, "plugin.json"), "action-demo")
		if (err == nil) != tc.valid {
			t.Fatalf("actions %s: got error %v, valid=%v", tc.actions, err, tc.valid)
		}
		if tc.valid {
			results, err := ValidatePluginDir(dir, filepath.Join(dir, ".collie"), dir, true)
			if err != nil || len(results) != 1 || !results[0].Valid {
				t.Fatalf("strict directory validation rejected message_actions: %+v (%v)", results, err)
			}
			for _, check := range results[0].Checks {
				if check.Name == "unknown_fields" {
					t.Fatalf("message_actions must be a recognized manifest field: %+v", check)
				}
			}
		}
	}
}

func TestLocalPluginMessageActionsAPI(t *testing.T) {
	t.Parallel()
	s, _, collieDir := newTestPluginServer(t)
	manifestActions := `[{"id":"inspect","title":"Inspect","scope":"topic","path":"/api/inspect"}]`
	for _, tc := range []struct {
		id, webURL, status string
		unsafe             bool
	}{
		{"static-actions", "http://127.0.0.1:9201", `{"state":"running"}`, false},
		{"dynamic-actions", "http://localhost:9202", `{"state":"running","message_actions":[{"id":"detail","title":"Details","scope":"message","path":"/api/detail"}]}`, false},
		{"clear-actions", "http://[::1]:9203", `{"state":"running","message_actions":[]}`, false},
		{"invalid-actions", "http://127.0.0.1:9204", `{"state":"running","message_actions":{"invalid":true}}`, false},
		{"external-actions", "https://outside.example", `{"state":"running"}`, false},
		{"missing-web", "", `{"state":"running"}`, false},
		{"stopped-actions", "http://127.0.0.1:9205", `{"state":"stopped"}`, false},
		{"error-actions", "http://127.0.0.1:9206", `{"state":"error"}`, false},
		{"unsafe-actions", "http://127.0.0.1:9207", `{"state":"running"}`, true},
		{"dynamic-web", "", `{"state":"running","web_url":"http://127.0.0.1:9208"}`, false},
	} {
		dir := filepath.Join(collieDir, "plugins", tc.id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf(`{"id":%q,"name":"Action Demo","description":"A sample plugin.","kind":"service","version":"1.0.0","web_url":%q,"message_actions":%s,"status_cmd":["${PLUGIN_DIR}/ctl.sh"]}`, tc.id, tc.webURL, manifestActions)
		path := filepath.Join(dir, "plugin.json")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if tc.unsafe {
			if err := os.Chmod(path, 0o666); err != nil {
				t.Fatal(err)
			}
		}
		writeTestExecutable(t, filepath.Join(dir, "ctl.sh"), "#!/bin/sh\nprintf '%s\\n' '"+tc.status+"'\n")
	}
	rec := doPluginReq(t, s.Routes(), "GET", "/api/super/plugins?refresh=1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list returned %d: %s", rec.Code, rec.Body.String())
	}
	var response LocalPluginsListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	byID := map[string]LocalPluginView{}
	for _, view := range response.Plugins {
		byID[view.ID] = view
	}
	for _, id := range []string{"static-actions", "dynamic-actions", "dynamic-web"} {
		view, ok := byID[id]
		if !ok || len(view.MessageActions) != 1 || view.WebProxyURL != "/plugins/"+id+"/" {
			t.Fatalf("expected safe actions for %s: %+v", id, view)
		}
	}
	if byID["dynamic-actions"].MessageActions[0].ID != "detail" {
		t.Error("dynamic action did not replace manifest")
	}
	if byID["invalid-actions"].State != "connected" {
		t.Error("malformed actions corrupted status state")
	}
	for _, id := range []string{"clear-actions", "invalid-actions", "external-actions", "missing-web", "stopped-actions", "error-actions", "unsafe-actions"} {
		view, ok := byID[id]
		if !ok || len(view.MessageActions) != 0 {
			t.Errorf("unexpected actions for %s: %+v", id, view)
		}
		raw, err := json.Marshal(view)
		if err != nil || strings.Contains(string(raw), `"message_actions"`) {
			t.Errorf("suppressed actions leaked into JSON for %s: %s (%v)", id, raw, err)
		}
	}
}

func TestLocalPluginMessageActionsRuntimeGatesAndClone(t *testing.T) {
	t.Parallel()
	m := &LocalPluginManager{}
	action := samplePluginMessageAction()
	action.Summary = true
	it := &discoveredLocalPlugin{id: "action-demo", manifest: LocalPluginManifest{WebURL: "http://127.0.0.1:9201", MessageActions: []LocalPluginMessageAction{action}}}
	probe := cachedPluginProbe{state: "connected", enabled: true}
	proxy := "/plugins/action-demo/"
	got := m.effectiveMessageActions(it, probe, proxy)
	if len(got) != 1 {
		t.Fatal("valid actions suppressed")
	}
	got[0].Title = "Changed"
	got[0].Summary = false
	if it.manifest.MessageActions[0].Title != "Inspect" || !it.manifest.MessageActions[0].Summary {
		t.Fatal("view mutation changed cached manifest")
	}
	for _, state := range []string{"", "connecting", "disabled", "unconfigured", "error"} {
		probe.state = state
		if len(m.effectiveMessageActions(it, probe, proxy)) != 0 {
			t.Errorf("actions exposed in state %q", state)
		}
	}
	probe.state = "connected"
	probe.enabled = false
	if len(m.effectiveMessageActions(it, probe, proxy)) != 0 {
		t.Fatal("disabled probe exposed actions")
	}
	probe.enabled = true
	it.meta.Disabled = true
	if len(m.effectiveMessageActions(it, probe, proxy)) != 0 {
		t.Fatal("disabled metadata exposed actions")
	}
	it.meta.Disabled = false
	if len(m.effectiveMessageActions(it, probe, "")) != 0 {
		t.Fatal("missing validated proxy exposed actions")
	}
	if len(m.effectiveMessageActions(nil, probe, proxy)) != 0 {
		t.Fatal("nil plugin exposed actions")
	}
}
