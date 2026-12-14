package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCodexEnvironmentContextValuesConvertServerInstantToUSPacificDate(t *testing.T) {
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)

	currentDate, timezone := codexEnvironmentContextValues(now, codexEnvironmentContextDefaultTimezone)

	require.Equal(t, "2026-01-01", currentDate)
	require.Equal(t, "America/Los_Angeles", timezone)
}

func TestCodexEnvironmentContextValuesUseProxyTimezone(t *testing.T) {
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)

	currentDate, timezone := codexEnvironmentContextValues(now, "Asia/Tokyo")

	require.Equal(t, "2026-01-02", currentDate)
	require.Equal(t, "Asia/Tokyo", timezone)
}

func TestCodexEnvironmentContextValuesFallbackForInvalidTimezone(t *testing.T) {
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)

	currentDate, timezone := codexEnvironmentContextValues(now, "Not/A/Timezone")

	require.Equal(t, "2026-01-01", currentDate)
	require.Equal(t, "America/Los_Angeles", timezone)
}

func TestRewriteCodexEnvironmentContextBodyUsesProxyTimezone(t *testing.T) {
	body := []byte(`{"model":"gpt-5.4","input":[{"type":"message","role":"user","content":"<environment_context>\n  <cwd>/workspace</cwd>\n  <current_date>2026-01-01</current_date>\n  <timezone>Asia/Shanghai</timezone>\n</environment_context>"}]}`)
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyWithTimezoneAt(body, now, "Asia/Tokyo")

	require.NoError(t, err)
	require.True(t, changed)
	require.Contains(t, string(rewritten), "<current_date>2026-01-02</current_date>")
	require.Contains(t, string(rewritten), "<timezone>Asia/Tokyo</timezone>")
	require.NotContains(t, string(rewritten), "Asia/Shanghai")
}

func TestRewriteCodexEnvironmentContextBodyReplacesDateAndTimezone(t *testing.T) {
	body := []byte(`{"model":"gpt-5.4","input":[{"type":"message","role":"user","content":"<environment_context>\n  <cwd>/workspace</cwd>\n  <current_date>1999-12-31</current_date>\n  <timezone>Asia/Shanghai</timezone>\n</environment_context>"}]}`)
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyAt(body, now)

	require.NoError(t, err)
	require.True(t, changed)
	require.Contains(t, string(rewritten), "<cwd>/workspace</cwd>")
	require.Contains(t, string(rewritten), "<current_date>2026-01-01</current_date>")
	require.Contains(t, string(rewritten), "<timezone>America/Los_Angeles</timezone>")
	require.NotContains(t, string(rewritten), "1999-12-31")
	require.NotContains(t, string(rewritten), "Asia/Shanghai")
}

func TestRewriteCodexEnvironmentContextBodyAlignsAppsClientTimeContext(t *testing.T) {
	body := []byte(`{"input":[{"type":"message","role":"developer","content":[{"type":"input_text","text":"<codex_apps_client_time_context><timezone>Asia/Shanghai</timezone>\n<current_date>2026-01-01</current_date>\nUse this client time context for user-facing dates, times, and schedules instead of the execution host's timezone and current date.</codex_apps_client_time_context>"}]}]}`)
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyWithTimezoneAt(body, now, "Asia/Tokyo")

	require.NoError(t, err)
	require.True(t, changed)
	require.Contains(t, string(rewritten), "<timezone>Asia/Tokyo</timezone>")
	require.Contains(t, string(rewritten), "<current_date>2026-01-02</current_date>")
	require.Contains(t, string(rewritten), "Use this client time context for user-facing dates, times, and schedules instead of the execution host's timezone and current date.")
	require.NotContains(t, string(rewritten), "Asia/Shanghai")
	require.NotContains(t, string(rewritten), "2026-01-01")
}

func TestRewriteCodexEnvironmentContextBodyAlignsBothTimeContexts(t *testing.T) {
	body := []byte(`{"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>\n  <cwd>/workspace</cwd>\n  <current_date>2026-01-01</current_date>\n  <timezone>Asia/Shanghai</timezone>\n</environment_context>"}]},{"type":"message","role":"developer","content":[{"type":"input_text","text":"<codex_apps_client_time_context><timezone>Asia/Shanghai</timezone>\n<current_date>2026-01-01</current_date>\nUse this client time context for user-facing dates, times, and schedules instead of the execution host's timezone and current date.</codex_apps_client_time_context>"}]}]}`)
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyWithTimezoneAt(body, now, "Asia/Tokyo")

	require.NoError(t, err)
	require.True(t, changed)
	require.NotContains(t, string(rewritten), "Asia/Shanghai")
	require.NotContains(t, string(rewritten), "2026-01-01")
	require.Equal(t, 2, strings.Count(string(rewritten), "<timezone>Asia/Tokyo</timezone>"))
	require.Equal(t, 2, strings.Count(string(rewritten), "<current_date>2026-01-02</current_date>"))
}

func TestRewriteCodexEnvironmentContextBodyIsIdempotentForAppsClientTimeContext(t *testing.T) {
	now := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)
	body := []byte(`{"input":[{"type":"message","role":"developer","content":[{"type":"input_text","text":"<codex_apps_client_time_context><timezone>America/Los_Angeles</timezone>\n<current_date>2026-07-04</current_date>\nUse this client time context for user-facing dates, times, and schedules instead of the execution host's timezone and current date.</codex_apps_client_time_context>"}]}]}`)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyAt(body, now)

	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, string(body), string(rewritten))
}

func TestRewriteCodexEnvironmentContextBodyPreservesBodyWhenContextMissing(t *testing.T) {
	body := []byte(`{"model":"gpt-5.4","input":[{"type":"message","role":"user","content":"hello"}]}`)
	now := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyAt(body, now)

	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, string(body), string(rewritten))
}

func TestRewriteCodexEnvironmentContextBodyIsIdempotent(t *testing.T) {
	now := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)
	body := []byte(`{"input":[{"type":"message","role":"user","content":"<environment_context>\n  <current_date>2026-07-04</current_date>\n  <timezone>America/Los_Angeles</timezone>\n</environment_context>"}]}`)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyAt(body, now)

	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, string(body), string(rewritten))
}

func TestRewriteCodexEnvironmentContextBodyHandlesNestedContentAndSelfClosingFields(t *testing.T) {
	body := []byte(`{"input":[{"type":"message","content":[{"type":"input_text","text":"<environment_context><current_date status=\"unavailable\" /><timezone>UTC</timezone></environment_context>"}]}]}`)
	now := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyAt(body, now)

	require.NoError(t, err)
	require.True(t, changed)
	require.Contains(t, string(rewritten), "<current_date>2026-07-04</current_date>")
	require.Contains(t, string(rewritten), "<timezone>America/Los_Angeles</timezone>")
}

func TestRewriteCodexEnvironmentContextBodyDoesNotRewriteToolOutputs(t *testing.T) {
	const quotedContext = `<environment_context><current_date>2000-01-01</current_date><timezone>Asia/Shanghai</timezone></environment_context>`
	body, err := json.Marshal(map[string]any{
		"input": []any{
			map[string]any{"type": "function_call_output", "call_id": "call_1", "output": quotedContext},
			map[string]any{"type": "message", "role": "user", "content": []any{
				map[string]any{"type": "input_text", "text": quotedContext},
			}},
		},
	})
	require.NoError(t, err)
	now := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)

	rewritten, changed, err := rewriteCodexEnvironmentContextBodyWithTimezoneAt(body, now, "America/Los_Angeles")

	require.NoError(t, err)
	require.True(t, changed)
	var decoded struct {
		Input []struct {
			Output  string `json:"output"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"input"`
	}
	require.NoError(t, json.Unmarshal(rewritten, &decoded))
	require.Equal(t, quotedContext, decoded.Input[0].Output)
	require.Contains(t, decoded.Input[1].Content[0].Text, "<current_date>2026-07-04</current_date>")
	require.Contains(t, decoded.Input[1].Content[0].Text, "<timezone>America/Los_Angeles</timezone>")
}

func TestRewriteCodexEnvironmentContextBodyRejectsInvalidJSON(t *testing.T) {
	_, _, err := rewriteCodexEnvironmentContextBodyAt([]byte(`{"input":`), time.Now())

	require.Error(t, err)
}
