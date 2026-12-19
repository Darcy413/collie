package collie

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// sessionStartInlineStartMarker / sessionStartInlineEndMarker bracket the
	// hub-inlined up-front memory block inside sessionStart() so cold-switch
	// transcript cleaners can strip it cleanly and Turn-1 prefixes stay cached.
	sessionStartInlineStartMarker = "Up-front memory (inlined by hub; already loaded, no need to re-read):"
	sessionStartInlineEndMarker   = "--- end up-front memory ---"

	// Safe byte caps for inlined up-front memory in sessionStart():
	//   - Per-file cap (8 KiB) avoids silently truncating an oversized file; any
	//     file above this cap is skipped and listed for explicit on-demand Read.
	//   - Total cap (16 KiB) keeps Turn-1 prompts compact while comfortably
	//     covering the 10 KiB up-front budget plus typical messages.md.
	sessionStartInlineMaxFileBytes  = 8 * 1024
	sessionStartInlineMaxTotalBytes = 16 * 1024
)

// Ordered from most stable to most dynamic so the Turn-1 prompt prefix achieves
// maximum Prompt Cache reuse across turns and session rotations.
var sessionStartUpFrontRelPaths = []string{
	"instructions.md",
	"notes/index.md",
	tasksIndexRelPath,
	"messages.md",
}

func sanitizeSessionStartInlineBody(raw []byte) string {
	s := strings.ToValidUTF8(string(raw), "\ufffd")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, sessionStartInlineEndMarker, "--- end up-front memory (escaped) ---")
	s = strings.TrimRight(s, "\n")
	if strings.TrimSpace(s) == "" {
		return "(empty)"
	}
	return s
}

// buildSessionStartInlineMemory reads up-front memory files under memDir within
// safe per-file and total byte caps. Any file that is absent, unreadable, or
// over budget is returned in unreadPaths so the caller can list it for Read.
func buildSessionStartInlineMemory(memDir, memPrefix string, maxFileBytes, maxTotalBytes int) (inlineBlock string, unreadPaths []string) {
	if maxFileBytes <= 0 {
		maxFileBytes = sessionStartInlineMaxFileBytes
	}
	if maxTotalBytes <= 0 {
		maxTotalBytes = sessionStartInlineMaxTotalBytes
	}
	if strings.TrimSpace(memPrefix) == "" {
		memPrefix = "memory"
	}
	if strings.TrimSpace(memDir) == "" {
		unreadPaths = make([]string, 0, len(sessionStartUpFrontRelPaths))
		for _, rel := range sessionStartUpFrontRelPaths {
			unreadPaths = append(unreadPaths, memPrefix+"/"+rel)
		}
		return "", unreadPaths
	}

	var b strings.Builder
	inlined := 0
	totalBytes := 0
	for _, rel := range sessionStartUpFrontRelPaths {
		disp := memPrefix + "/" + rel
		disk := filepath.Join(memDir, filepath.FromSlash(rel))
		fi, err := os.Stat(disk)
		if err != nil || fi.IsDir() || fi.Size() > int64(maxFileBytes) || int64(totalBytes)+fi.Size() > int64(maxTotalBytes) {
			unreadPaths = append(unreadPaths, disp)
			continue
		}
		raw, rerr := os.ReadFile(disk)
		if rerr != nil || len(raw) > maxFileBytes || totalBytes+len(raw) > maxTotalBytes {
			unreadPaths = append(unreadPaths, disp)
			continue
		}
		if inlined == 0 {
			b.WriteString(sessionStartInlineStartMarker)
			b.WriteByte('\n')
		}
		totalBytes += len(raw)
		inlined++
		fmt.Fprintf(&b, "=== %s ===\n%s\n", disp, sanitizeSessionStartInlineBody(raw))
	}
	if inlined == 0 {
		return "", unreadPaths
	}
	b.WriteString(sessionStartInlineEndMarker)
	b.WriteByte('\n')
	return b.String(), unreadPaths
}
