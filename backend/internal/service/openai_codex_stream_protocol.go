package service

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"golang.org/x/mod/semver"
)

const (
	codexExcludeHeader             = "X-Codex-Exclude"
	codexExcludeStreamFieldsHeader = "X-Codex-Exclude-Stream-Fields"
)

func usesFirstPartyOpenAIResponses(account *Account) bool {
	if account == nil || (account.Platform != "" && !account.IsOpenAI()) {
		return false
	}
	return account.UsesOpenAICodexProtocol() ||
		(account.IsOpenAIApiKey() && isOfficialOpenAIModelsBaseURL(account.GetOpenAIBaseURL()))
}

func copyCodexResponsesExclusionHeaders(c *gin.Context, account *Account, dst http.Header) {
	if c == nil || c.Request == nil || !isCodexNativeResponsesIngress(c) ||
		isOpenAIResponsesCompactPath(c) || isOpenAICompatMessagesBridgeContext(c) {
		return
	}
	src := c.Request.Header
	if len(src.Values(codexExcludeHeader)) == 0 && len(src.Values(codexExcludeStreamFieldsHeader)) == 0 {
		return
	}
	if !usesFirstPartyOpenAIResponses(account) {
		return
	}
	for _, name := range [...]string{codexExcludeHeader, codexExcludeStreamFieldsHeader} {
		if values := src.Values(name); len(values) > 0 {
			dst[name] = append([]string(nil), values...)
		}
	}
}

// Codex 0.172.0 recognizes statusless overload events and honors Retry-After.
// Use the downstream engine version, independent of any upstream UA override.
func acceptsNativeCodexCapacityErrors(c *gin.Context) bool {
	if c == nil || c.Request == nil || !isCodexNativeResponsesIngress(c) ||
		isOpenAICompatMessagesBridgeContext(c) {
		return false
	}
	userAgent := c.GetHeader("User-Agent")
	if !openai.IsCodexOfficialClientByHeaders(userAgent, c.GetHeader("Originator")) {
		return false
	}
	version := "v" + strings.TrimPrefix(openai.CodexUserAgentVersion(userAgent), "v")
	return semver.IsValid(version) && semver.Compare(version, "v0.172.0") >= 0
}

func isBareCodexCapacityError(payload []byte, eventType string) bool {
	return eventType == "error" && nativeCodexCapacityErrorCode(payload, eventType) != ""
}

func isCodexNativeCapacityCode(code string) bool {
	return code == "server_is_overloaded" || code == "policy_capacity_unavailable"
}

func nativeCodexCapacityErrorCode(payload []byte, eventType string) string {
	switch eventType {
	case "error":
		values := gjson.GetManyBytes(payload, "type", "error.code")
		if code := values[1].String(); values[0].String() == "error" && isCodexNativeCapacityCode(code) {
			return code
		}
	case "response.failed":
		code := gjson.GetBytes(payload, "response.error.code").String()
		if isCodexNativeCapacityCode(code) || code == "slow_down" {
			return code
		}
	}
	return ""
}

func openAIStreamCapacityErrorForClient(payload []byte, eventType string, native bool) []byte {
	if native && nativeCodexCapacityErrorCode(payload, eventType) != "" {
		return payload
	}
	updated, _ := sanitizeOpenAICapacityShedErrorCodeForClient(payload)
	return updated
}

// NativeCodexCapacityFailoverEvent rebuilds a capacity failure after failover
// is exhausted. A unary compact error needs a terminal SSE event if the
// original request used the compact streaming bridge.
func NativeCodexCapacityFailoverEvent(c *gin.Context, failover *UpstreamFailoverError, stream bool) (string, []byte) {
	if failover == nil || !failover.firstPartyOpenAI || !acceptsNativeCodexCapacityErrors(c) {
		return "", nil
	}
	var eventType, code, message string
	var source []byte
	if frame := failover.StreamFailedFrame; stream && frame != nil {
		source, message = frame.Payload, frame.Message
		eventType = gjson.GetBytes(source, "type").String()
		code = nativeCodexCapacityErrorCode(source, eventType)
	} else if openAICompactClientWantsStream(c) {
		source, message = failover.ResponseBody, failover.ClientMessage
		eventType = "response.failed"
		upstreamCode := gjson.GetBytes(source, "error.code").String()
		if isCodexNativeCapacityCode(upstreamCode) || upstreamCode == "slow_down" {
			code = upstreamCode
			if message == "" {
				message = openAICapacityShedClientMessage("", source)
			}
		}
	}
	if code == "" {
		return "", nil
	}
	errorBody := gin.H{"code": code, "message": message}
	if retryAfter := codexStreamRetryAfter(source, failover.ResponseHeaders); retryAfter != "" {
		errorBody["headers"] = map[string]string{"Retry-After": retryAfter}
	}
	payload, _ := json.Marshal(gin.H{
		"type":            eventType,
		"sequence_number": openAIResponsesFailedSequenceNumber(source),
		"error":           errorBody,
	})
	if eventType == "response.failed" {
		ctx := c.Request.Context()
		model, _ := ctx.Value(ctxkey.Model).(string)
		createdAt := gjson.GetBytes(source, "response.created_at").Int()
		payload = buildOpenAIWSHTTPBridgeFailedEvent("", compositeClientModel(ctx, model), createdAt, payload, message, nil)
	}
	return eventType, payload
}

// Codex reads Retry-After from the error object on response.failed, and from
// either the error or event headers on a bare error. Copy only that advice
// when replacing an event with a synthesized failure.
func codexStreamRetryAfter(payload []byte, fallback http.Header) string {
	for _, path := range [...]string{"response.error.headers", "error.headers", "headers"} {
		var retryAfter string
		gjson.GetBytes(payload, path).ForEach(func(key, value gjson.Result) bool {
			if strings.EqualFold(key.String(), "Retry-After") {
				retryAfter = validCodexRetryAfter(value.String())
			}
			return retryAfter == ""
		})
		if retryAfter != "" {
			return retryAfter
		}
	}
	return validCodexRetryAfter(fallback.Get("Retry-After"))
}

func validCodexRetryAfter(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 128 || strings.ContainsAny(value, "\r\n") {
		return ""
	}
	if _, err := strconv.ParseUint(value, 10, 63); err == nil {
		return value
	}
	if _, err := http.ParseTime(value); err == nil {
		return value
	}
	return ""
}
