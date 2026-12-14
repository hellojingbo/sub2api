package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const nativeCodexStreamUA = "codex-tui/0.172.0 (Linux 6.8.0; x86_64) xterm-256color (codex-tui; 0.172.0)"

func TestCodexStreamExclusionsOnWebSocketHandshake(t *testing.T) {
	for _, tt := range []struct {
		name    string
		account *Account
		want    []string
	}{
		{
			name:    "ChatGPT",
			account: &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "test-account"}},
			want:    []string{"tools", "usage.attribution"},
		},
		{
			name:    "OpenAI API",
			account: &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey},
			want:    []string{"tools", "usage.attribution"},
		},
		{
			name:    "compatible upstream",
			account: &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://responses.example.com"}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
			c.Request.Header.Add(codexExcludeHeader, "tools")
			c.Request.Header.Add(codexExcludeHeader, "usage.attribution")
			c.Request.Header.Set(codexExcludeStreamFieldsHeader, "delta.sequence_number")
			service := &OpenAIGatewayService{}
			decision := OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2}
			headers, _, err := service.buildOpenAIWSHeaders(c.Request.Context(), c, tt.account, "local", decision, true, "", "", "", "gpt-5.2", "")
			require.NoError(t, err)
			require.Equal(t, tt.want, headers.Values(codexExcludeHeader))
			if tt.want != nil {
				require.Equal(t, "delta.sequence_number", headers.Get(codexExcludeStreamFieldsHeader))
			} else {
				require.Empty(t, headers.Values(codexExcludeStreamFieldsHeader))
			}
		})
	}
}

func TestCodexStreamExclusionsControlWebSocketReuse(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 4
	cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 4
	pool := newOpenAIWSConnPool(cfg)
	dialer := &openAIWSCountingDialer{}
	pool.setClientDialerForTest(dialer)
	request := openAIWSAcquireRequest{
		Account: &Account{ID: 128, Platform: PlatformOpenAI, Type: AccountTypeAPIKey},
		WSURL:   "wss://api.openai.com/v1/responses",
	}

	acquire := func(headers http.Header, reused bool) {
		t.Helper()
		request.Headers = headers
		lease, err := pool.Acquire(context.Background(), request)
		require.NoError(t, err)
		require.Equal(t, reused, lease.Reused())
		lease.Release()
	}
	headers := http.Header{codexExcludeHeader: {"tools"}, codexExcludeStreamFieldsHeader: {"delta.sequence_number"}}
	acquire(headers, false)
	acquire(headers.Clone(), true)
	otherExclude := headers.Clone()
	otherExclude.Set(codexExcludeHeader, "tools,usage.attribution")
	acquire(otherExclude, false)
	otherStreamFields := headers.Clone()
	otherStreamFields.Set(codexExcludeStreamFieldsHeader, "reasoning.added.encrypted_content")
	acquire(otherStreamFields, false)
	acquire(headers, true)
	require.Equal(t, 3, dialer.DialCount())
}

func codexCapacityStreamForTest() string {
	return "event: response.output_text.delta\n" +
		`data: {"type":"response.output_text.delta","response_id":"resp_1","delta":"partial"}` + "\n\n" +
		"event: error\n" +
		`data: {"type":"error","error":{"code":"server_is_overloaded","message":"upstream overloaded","headers":{"retry-after":"8"}}}` + "\n\n" +
		"event: response.failed\n" +
		`data: {"type":"response.failed","response":{"id":"resp_1","status":"failed","error":{"code":"server_is_overloaded","message":"upstream overloaded"},"usage":{"input_tokens":9,"output_tokens":2}}}` + "\n\n"
}

func TestCodexStreamCapacityErrorPreservesEventAndDrainsUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, mode := range []string{"transformed", "passthrough", "websocket bridge"} {
		t.Run(mode, func(t *testing.T) {
			account := &Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			c.Request.Header.Set("User-Agent", nativeCodexStreamUA)
			c.Request.Header.Set("Originator", "codex-tui")
			account.Credentials = map[string]any{"chatgpt_account_id": "test-account"}
			resp := &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(codexCapacityStreamForTest())),
			}
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			switch mode {
			case "transformed":
				result, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "gpt-5.2", "gpt-5.2")
				require.ErrorContains(t, err, "upstream overloaded")
				require.Equal(t, 9, result.usage.InputTokens)
				require.Equal(t, 2, result.usage.OutputTokens)
			case "passthrough":
				result, err := svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "gpt-5.2", "gpt-5.2")
				require.ErrorContains(t, err, "upstream overloaded")
				require.Equal(t, 9, result.usage.InputTokens)
				require.Equal(t, 2, result.usage.OutputTokens)
			case "websocket bridge":
				svc.httpUpstream = &httpUpstreamRecorder{resp: resp}
				frame := []byte(`{"type":"response.create","model":"gpt-5.2","input":"hi"}`)
				var messages []string
				result, err := svc.proxyOpenAIWSHTTPBridgeTurn(c.Request.Context(), c, account, "local", frame, len(frame), "gpt-5.2", "", "", "", "", 2, nil, func(payload []byte) error {
					messages = append(messages, string(payload))
					return nil
				})
				require.NoError(t, err)
				require.Equal(t, 9, result.Usage.InputTokens)
				require.Equal(t, 2, result.Usage.OutputTokens)
				require.Len(t, messages, 2)
				require.Equal(t, "response.output_text.delta", gjson.Get(messages[0], "type").String())
				require.Equal(t, "error", gjson.Get(messages[1], "type").String())
				require.Equal(t, "server_is_overloaded", gjson.Get(messages[1], "error.code").String())
				require.Equal(t, "8", gjson.Get(messages[1], "error.headers.retry-after").String())
				return
			}
			body := rec.Body.String()
			require.Contains(t, body, "partial")
			require.Equal(t, 1, strings.Count(body, "event: error\n"))
			require.Contains(t, body, `"code":"server_is_overloaded"`)
			require.Contains(t, body, `"retry-after":"8"`)
			require.NotContains(t, body, "response.failed")
		})
	}
}

func TestNativeCodexCapacityFailoverEvent(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request.Header.Set("User-Agent", nativeCodexStreamUA)
	failover := &UpstreamFailoverError{
		ResponseHeaders:  http.Header{"Retry-After": {"41"}, "X-Internal": {"hidden"}},
		firstPartyOpenAI: true,
		StreamFailedFrame: &OpenAIStreamFailedFrame{
			Platform: PlatformOpenAI,
			Payload:  []byte(`{"type":"response.failed","response":{"id":"upstream","created_at":1760000000,"error":{"code":"server_is_overloaded","message":"private upstream detail","headers":{"retry-after":"0","X-Internal":"hidden"}}}}`),
			Message:  "public capacity error",
		},
	}
	eventType, payload := NativeCodexCapacityFailoverEvent(c, failover, true)
	require.Equal(t, "response.failed", eventType)
	require.Equal(t, "server_is_overloaded", gjson.GetBytes(payload, "response.error.code").String())
	require.Equal(t, "public capacity error", gjson.GetBytes(payload, "response.error.message").String())
	require.Equal(t, "0", gjson.GetBytes(payload, "response.error.headers.Retry-After").String())
	require.NotContains(t, string(payload), "X-Internal")

	failover.StreamFailedFrame.Payload = []byte(`{"type":"error","error":{"code":"server_is_overloaded"}}`)
	eventType, payload = NativeCodexCapacityFailoverEvent(c, failover, true)
	require.Equal(t, "error", eventType)
	require.Equal(t, "41", gjson.GetBytes(payload, "error.headers.Retry-After").String())

	c.Request.Header.Set("User-Agent", strings.ReplaceAll(nativeCodexStreamUA, "0.172.0", "0.172.0-alpha.1"))
	_, payload = NativeCodexCapacityFailoverEvent(c, failover, true)
	require.Empty(t, payload)
}

func TestNativeCodexCapacityFailoverEventBridgesUnaryCompact(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses/compact", nil)
	c.Request.Header.Set("User-Agent", nativeCodexStreamUA)
	MarkOpenAICompactClientStream(c)
	service := &OpenAIGatewayService{}
	failover := service.newOpenAIAccountFailoverError(
		&Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth},
		http.StatusServiceUnavailable, http.Header{"Retry-After": {"15"}},
		[]byte(`{"error":{"code":"server_is_overloaded","message":"upstream overloaded"}}`),
		"upstream overloaded", false, false,
	)
	eventType, payload := NativeCodexCapacityFailoverEvent(c, failover, false)
	require.Equal(t, "response.failed", eventType)
	require.Equal(t, "server_is_overloaded", gjson.GetBytes(payload, "response.error.code").String())
	require.Equal(t, "15", gjson.GetBytes(payload, "response.error.headers.Retry-After").String())
}

func TestCodexCompactCapacityFailureKeepsRetryAfter(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses/compact", nil)
	c.Request.Header.Set("User-Agent", nativeCodexStreamUA)
	writeOpenAICompactSSEFailureWithCode(c, http.StatusServiceUnavailable, "server_is_overloaded", "upstream overloaded", "8",
		acceptsNativeCodexCapacityErrors(c))
	require.Contains(t, rec.Body.String(), "event: response.failed\n")
	require.Contains(t, rec.Body.String(), `"code":"server_is_overloaded"`)
	require.Contains(t, rec.Body.String(), `"Retry-After":"8"`)
}
