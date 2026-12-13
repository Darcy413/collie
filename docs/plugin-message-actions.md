# Message actions for local plugins

A local plugin can add a button to the action bar of a message in Chat with Collie.
Collie draws the button and the details panel. The plugin supplies JSON over its
existing loopback web endpoint. This works with the sidebar disabled.

## Declare an action

Add this field to `plugin.json` and run `collie plugin validate --strict ./review`
from the parent of your plugin directory.

```json
{
  "message_actions": [
    {
      "id": "checks",
      "title": "Review checks",
      "icon": "git",
      "scope": "topic",
      "path": "/checks",
      "summary": true
    }
  ]
}
```

The Hub includes actions in `GET /api/super/plugins` only when the plugin is
enabled, connected and has a valid proxied `web_url`. The UI follows plugin
list order and then declaration order. Each plugin can declare up to four actions.

| Field | Meaning |
| --- | --- |
| `id` | Required and unique within the plugin. Use `^[a-z][a-z0-9_-]{0,31}$`. |
| `title` | Required accessible label and default panel title. Use a single line of up to 48 characters. |
| `title_zh` | Optional Chinese label with the same constraints. Falls back to `title`. |
| `icon` | Optional built-in `plug` (default), `chat`, `cpu`, `git` or `terminal`. |
| `scope` | Required. Choose `message` for one entry or `topic` for a shared result keyed by the topic root. |
| `path` | Required path inside the plugin proxy, up to 2,048 bytes. Each segment starts with a slash and contains only ASCII letters, digits, underscores or hyphens. |
| `summary` | Optional boolean for topic actions. Enables periodic badge requests. Defaults to false. |
| `topic_context` | Optional boolean for topic actions. Enables the membership header described below. Defaults to false. |

The JSON output of `status_cmd` may replace the full array with the same schema.
Omitting the field keeps the manifest value. An empty array, `null` or an invalid
override hides all actions for that probe. Unknown action fields are rejected.

## Serve details on click

Implement a side-effect-free GET handler at the declared path. The browser uses
the authenticated, same-origin plugin proxy. The example above sends this request.

```http
GET /plugins/review/checks?view=detail&lang=en&topic_id=e1 HTTP/1.1
X-Collie-Message-Action: checks
```

The plugin receives the request at `/checks`. For message scope, expect
`message_id=e2` in place of `topic_id=e1`. Localize display strings using
`lang` (`en` or `zh`). Return `application/json` with string display fields.

```json
{
  "title": "Review checks",
  "metrics": [
    {"label": "Checks passed", "value": "12 of 12", "exact": "12 passed, 0 failed"}
  ],
  "groups": [
    {
      "title": "Content",
      "subtitle": "Field guide",
      "collapsed": true,
      "rows": [
        {"label": "Reading time", "value": "3 min", "exact": "2 minutes, 54 seconds"}
      ]
    }
  ],
  "note": "Checked the latest revision of the field guide."
}
```

Include at least one metric, group or note. The panel shows up to eight metrics,
64 groups and 64 rows per group. Each group needs a title. Set `collapsed` to
`true` for an expandable group. Optional `exact` text appears on hover.
The client shares the latest in-flight detail for each action and reuses the
result for three seconds. Escape or a click outside closes the panel.

## Optional topic badges

When `summary` is true, Collie batches visible topics into one GET per action
with `view=summary&lang=en&topic_id=e1&topic_id=e8`. A request covers up to 64
distinct topics. Use short values and omit topics without a badge.

```json
{"badges":{"e1":{"value":"12 of 12","exact":"All 12 checks passed"}}}
```

The client coalesces visibility changes for 150 ms and normally refreshes
every ten seconds while the chat is visible. Unchanged results and failed
requests slow polling to about once every 30 seconds. A failure clears stale
badges. Compact layouts can hide the value beside the icon.

## Privacy and limits

By default the plugin receives only the requested IDs, action ID, language
and view as action data. Enable `topic_context` only if the plugin must resolve
membership across topics. It sends **all known topics**, including other topics,
in `X-Collie-Topics` as Base64-encoded UTF-8 JSON. The projection includes entry
IDs, worker names and ownership flags. It excludes message text, session metadata
and file paths. A projection over 45,000 bytes suppresses the request.

```json
[{"root_id":"e1","entry_ids":["e1","e2"],"worker_links":{"writer":{"owns":true,"topic_match":true,"entry_id":"e1"}}}]
```

Treat request data as untrusted input. Check origin and access in the service
and keep the listener private. Local plugins run with the user's permissions.
The action renderer accepts plain text only and never runs plugin scripts or
loads plugin markup. It rejects redirects, limits responses to 256 KiB and
cancels requests after ten seconds. Failures stay local to the action.
