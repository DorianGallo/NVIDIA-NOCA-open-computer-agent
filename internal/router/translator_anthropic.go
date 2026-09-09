// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// AnthropicTranslator converts between OpenAI-compatible and Anthropic API formats.
type AnthropicTranslator struct{}

// ─── Task 6: Request Translation ─────────────────────────────────────────────

func (t *AnthropicTranslator) TranslateRequest(body []byte, route Route, provider Provider, path string) (TranslatedRequest, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return TranslatedRequest{}, fmt.Errorf("anthropic translator: unmarshal request: %w", err)
	}

	// Reject n > 1 (Anthropic does not support multiple completions)
	if n, ok := payload["n"]; ok {
		switch v := n.(type) {
		case float64:
			if v > 1 {
				return TranslatedRequest{}, fmt.Errorf("anthropic translator: n > 1 is not supported")
			}
		}
	}

	// Rewrite model
	payload["model"] = route.Model

	// Extract system messages → top-level "system" field
	if msgs, ok := payload["messages"].([]any); ok {
		var systemParts []string
		var rest []any
		for _, m := range msgs {
			msg, ok := m.(map[string]any)
			if !ok {
				rest = append(rest, m)
				continue
			}
			if msg["role"] == "system" {
				if content, ok := msg["content"].(string); ok {
					systemParts = append(systemParts, content)
				}
			} else {
				rest = append(rest, m)
			}
		}
		if len(systemParts) > 0 {
			payload["system"] = strings.Join(systemParts, "\n")
		}
		payload["messages"] = rest
	}

	// Convert multimodal content blocks: OpenAI image_url → Anthropic image.
	if msgs, ok := payload["messages"].([]any); ok {
		for i, m := range msgs {
			msg, ok := m.(map[string]any)
			if !ok {
				continue
			}
			contentArr, ok := msg["content"].([]any)
			if !ok {
				continue // string content, no conversion needed
			}
			converted := make([]any, 0, len(contentArr))
			for _, block := range contentArr {
				b, ok := block.(map[string]any)
				if !ok {
					converted = append(converted, block)
					continue
				}
				if b["type"] == "image_url" {
					converted = append(converted, convertImageBlock(b))
				} else {
					converted = append(converted, b)
				}
			}
			msg["content"] = converted
			msgs[i] = msg
		}
		payload["messages"] = msgs
	}

	// Rename stop → stop_sequences
	if stop, ok := payload["stop"]; ok {
		payload["stop_sequences"] = stop
		delete(payload, "stop")
	}

	// Convert OpenAI tool format → Anthropic tool format
	if tools, ok := payload["tools"].([]any); ok {
		anthropicTools := make([]any, 0, len(tools))
		for _, tool := range tools {
			toolMap, ok := tool.(map[string]any)
			if !ok {
				anthropicTools = append(anthropicTools, tool)
				continue
			}
			if fn, ok := toolMap["function"].(map[string]any); ok {
				anthropicTool := map[string]any{
					"name":         fn["name"],
					"input_schema": fn["parameters"],
				}
				if desc, ok := fn["description"]; ok {
					anthropicTool["description"] = desc
				}
				anthropicTools = append(anthropicTools, anthropicTool)
			} else {
				anthropicTools = append(anthropicTools, tool)
			}
		}
		payload["tools"] = anthropicTools
	}

	// Convert response_format to a system instruction since Anthropic
	// doesn't support it natively.
	if rf, ok := payload["response_format"].(map[string]any); ok {
		if rf["type"] == "json_object" {
			hint := "Respond with valid JSON only. Do not include any text outside the JSON object."
			if existing, ok := payload["system"].(string); ok {
				payload["system"] = existing + "\n" + hint
			} else {
				payload["system"] = hint
			}
		}
	}

	// Remove n (even n=1 is unsupported by Anthropic).
	delete(payload, "n")

	// Remove unsupported fields.
	for _, field := range []string{
		"frequency_penalty",
		"presence_penalty",
		"logprobs",
		"top_logprobs",
		"response_format",
	} {
		delete(payload, field)
	}

	// Build URL: always baseURL + /v1/messages
	baseURL, err := ResolveBaseURL(provider)
	if err != nil {
		return TranslatedRequest{}, fmt.Errorf("anthropic translator: resolve base URL: %w", err)
	}

	apiKey, err := ResolveAPIKey(provider)
	if err != nil {
		return TranslatedRequest{}, fmt.Errorf("anthropic translator: resolve API key: %w", err)
	}

	rewritten, err := json.Marshal(payload)
	if err != nil {
		return TranslatedRequest{}, fmt.Errorf("anthropic translator: marshal rewritten body: %w", err)
	}

	headers := map[string]string{
		"anthropic-version": "2023-06-01",
		"Content-Type":      "application/json",
	}
	if apiKey != "" {
		headers["x-api-key"] = apiKey
	}

	return TranslatedRequest{
		Body:    rewritten,
		URL:     baseURL + "/v1/messages",
		Headers: headers,
	}, nil
}

// convertImageBlock converts an OpenAI image_url content block to Anthropic's
// image format. OpenAI uses {"type":"image_url","image_url":{"url":"data:image/png;base64,..."}}
// while Anthropic uses {"type":"image","source":{"type":"base64","media_type":"image/png","data":"..."}}.
func convertImageBlock(block map[string]any) map[string]any {
	imgURL, ok := block["image_url"].(map[string]any)
	if !ok {
		return block
	}
	dataURI, ok := imgURL["url"].(string)
	if !ok {
		return block
	}

	// Parse data URI: "data:<media_type>;base64,<data>"
	mediaType, base64Data, ok := parseDataURI(dataURI)
	if !ok {
		// Not a data URI (could be a URL) — Anthropic doesn't support URL images,
		// pass through and let the API return an error.
		return block
	}

	return map[string]any{
		"type": "image",
		"source": map[string]any{
			"type":       "base64",
			"media_type": mediaType,
			"data":       base64Data,
		},
	}
}

// parseDataURI extracts media type and base64 data from a data URI.
// Returns ("", "", false) if the string is not a valid data URI.
func parseDataURI(uri string) (mediaType, data string, ok bool) {
	// Expected format: "data:<mediaType>;base64,<data>"
	if !strings.HasPrefix(uri, "data:") {
		return "", "", false
	}
	rest := uri[5:] // strip "data:"

	semicolon := strings.Index(rest, ";base64,")
	if semicolon < 0 {
		return "", "", false
	}

	mediaType = rest[:semicolon]
	data = rest[semicolon+8:] // strip ";base64,"
	return mediaType, data, true
}

// ─── Task 7: Response Translation ────────────────────────────────────────────

// mapStopReason converts Anthropic stop_reason values to OpenAI finish_reason values.
func mapStopReason(reason string) string {
	switch reason {
	case "end_turn", "stop_sequence":
		return "stop"
	case "max_tokens":
		return "length"
	case "tool_use":
		return "tool_calls"
	default:
		return "stop"
	}
}

func (t *AnthropicTranslator) TranslateResponse(body []byte) ([]byte, error) {
	var anthropic map[string]any
	if err := json.Unmarshal(body, &anthropic); err != nil {
		return nil, fmt.Errorf("anthropic translator: unmarshal response: %w", err)
	}

	// Process content blocks
	var textContent string
	var toolCalls []any

	if content, ok := anthropic["content"].([]any); ok {
		for _, block := range content {
			b, ok := block.(map[string]any)
			if !ok {
				continue
			}
			switch b["type"] {
			case "text":
				if txt, ok := b["text"].(string); ok {
					textContent += txt
				}
			case "tool_use":
				// Convert input map → JSON string for arguments
				argsBytes, err := json.Marshal(b["input"])
				if err != nil {
					argsBytes = []byte("{}")
				}
				toolCalls = append(toolCalls, map[string]any{
					"id":   b["id"],
					"type": "function",
					"function": map[string]any{
						"name":      b["name"],
						"arguments": string(argsBytes),
					},
				})
			}
		}
	}

	// Build message
	message := map[string]any{"role": "assistant"}
	if textContent != "" {
		message["content"] = textContent
	} else {
		message["content"] = nil
	}
	if len(toolCalls) > 0 {
		message["tool_calls"] = toolCalls
	}

	// finish_reason
	stopReason, _ := anthropic["stop_reason"].(string)
	finishReason := mapStopReason(stopReason)

	// usage
	var promptTokens, completionTokens float64
	if usage, ok := anthropic["usage"].(map[string]any); ok {
		promptTokens, _ = usage["input_tokens"].(float64)
		completionTokens, _ = usage["output_tokens"].(float64)
	}

	openAIResp := map[string]any{
		"id":     anthropic["id"],
		"object": "chat.completion",
		"choices": []any{
			map[string]any{
				"index":         0,
				"message":       message,
				"finish_reason": finishReason,
			},
		},
		"usage": map[string]any{
			"prompt_tokens":     promptTokens,
			"completion_tokens": completionTokens,
			"total_tokens":      promptTokens + completionTokens,
		},
	}

	out, err := json.Marshal(openAIResp)
	if err != nil {
		return nil, fmt.Errorf("anthropic translator: marshal openai response: %w", err)
	}
	return out, nil
}

// ─── Task 8: Streaming Translation ───────────────────────────────────────────

// streamToolCall tracks partial tool call state during streaming.
type streamToolCall struct {
	Index int
	ID    string
	Name  string
}

// openAIStreamChunk builds an OpenAI-style streaming chunk map.
func openAIStreamChunk(id any, delta map[string]any) map[string]any {
	return map[string]any{
		"id":     id,
		"object": "chat.completion.chunk",
		"choices": []any{
			map[string]any{
				"index": 0,
				"delta": delta,
			},
		},
	}
}

// writeSSE marshals data to JSON and writes it as an SSE data line.
func writeSSE(w io.Writer, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
}

// toString safely converts any value to string.
func toString(v any) string {
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func (t *AnthropicTranslator) TranslateStream(reader io.Reader) io.Reader {
	pr, pw := io.Pipe()

	go func() {
		scanner := bufio.NewScanner(reader)
		defer func() { _ = pw.CloseWithError(scanner.Err()) }()
		var currentEvent string
		var msgID any = "msg_stream"
		var currentTool *streamToolCall
		var toolIndex int

		for scanner.Scan() {
			line := scanner.Text()

			if after, ok := strings.CutPrefix(line, "event: "); ok {
				currentEvent = after
				continue
			}

			rawData, ok := strings.CutPrefix(line, "data: ")
			if !ok {
				continue
			}
			var event map[string]any
			if err := json.Unmarshal([]byte(rawData), &event); err != nil {
				continue
			}

			switch currentEvent {
			case "message_start":
				if msg, ok := event["message"].(map[string]any); ok {
					if id, ok := msg["id"]; ok {
						msgID = id
					}
				}
				// Emit initial role chunk
				chunk := openAIStreamChunk(msgID, map[string]any{"role": "assistant", "content": ""})
				writeSSE(pw, chunk)

			case "content_block_start":
				cb, ok := event["content_block"].(map[string]any)
				if !ok {
					continue
				}
				if cb["type"] == "tool_use" {
					currentTool = &streamToolCall{
						Index: toolIndex,
						ID:    toString(cb["id"]),
						Name:  toString(cb["name"]),
					}
					// Emit tool call start chunk
					tc := map[string]any{
						"index": toolIndex,
						"id":    currentTool.ID,
						"type":  "function",
						"function": map[string]any{
							"name":      currentTool.Name,
							"arguments": "",
						},
					}
					chunk := openAIStreamChunk(msgID, map[string]any{"tool_calls": []any{tc}})
					writeSSE(pw, chunk)
					toolIndex++
				}

			case "content_block_delta":
				delta, ok := event["delta"].(map[string]any)
				if !ok {
					continue
				}
				switch delta["type"] {
				case "text_delta":
					text := toString(delta["text"])
					chunk := openAIStreamChunk(msgID, map[string]any{"content": text})
					writeSSE(pw, chunk)
				case "input_json_delta":
					partial := toString(delta["partial_json"])
					if currentTool != nil {
						tc := map[string]any{
							"index": currentTool.Index,
							"function": map[string]any{
								"arguments": partial,
							},
						}
						chunk := openAIStreamChunk(msgID, map[string]any{"tool_calls": []any{tc}})
						writeSSE(pw, chunk)
					}
				}

			case "message_delta":
				d, ok := event["delta"].(map[string]any)
				if !ok {
					continue
				}
				stopReason := toString(d["stop_reason"])
				finishReason := mapStopReason(stopReason)
				finishChunk := map[string]any{
					"id":     msgID,
					"object": "chat.completion.chunk",
					"choices": []any{
						map[string]any{
							"index":         0,
							"delta":         map[string]any{},
							"finish_reason": finishReason,
						},
					},
				}
				writeSSE(pw, finishChunk)

			case "message_stop":
				_, _ = fmt.Fprint(pw, "data: [DONE]\n\n")
			}
		}
	}()

	return pr
}
