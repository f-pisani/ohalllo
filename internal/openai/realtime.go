package openai

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gorilla/websocket"
	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/realtime"
	"github.com/openai/openai-go/v3/shared/constant"

	"ohalllo/internal/config"
)

const realtimeEndpoint = "wss://api.openai.com/v1/realtime?model=%s"

func Dial(ctx context.Context, apiKey, model string) (*websocket.Conn, *http.Response, error) {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+apiKey)

	dialer := websocket.Dialer{}
	return dialer.DialContext(ctx, fmt.Sprintf(realtimeEndpoint, model), header)
}

func SessionUpdate(cfg config.Config) map[string]any {
	audioFormat := realtime.RealtimeAudioFormatsUnionParam{
		OfAudioPCMU: &realtime.RealtimeAudioFormatsAudioPCMUParam{
			Type: "audio/pcmu",
		},
	}

	audioInput := realtime.RealtimeAudioConfigInputParam{
		Format: audioFormat,
		TurnDetection: realtime.RealtimeAudioInputTurnDetectionUnionParam{
			OfServerVad: &realtime.RealtimeAudioInputTurnDetectionServerVadParam{
				CreateResponse:    openai.Bool(true),
				InterruptResponse: openai.Bool(true),
				SilenceDurationMs: openai.Int(600),
				PrefixPaddingMs:   openai.Int(300),
			},
		},
	}

	if cfg.EnableTranscription {
		audioInput.Transcription = realtime.AudioTranscriptionParam{
			Model: realtime.AudioTranscriptionModel(cfg.TranscriptionModel),
		}
	}

	session := realtime.RealtimeSessionCreateRequestParam{
		Type:             constant.Realtime("realtime"),
		Instructions:     openai.String(cfg.AgentInstructions),
		OutputModalities: []string{"audio"},
		Audio: realtime.RealtimeAudioConfigParam{
			Input: audioInput,
			Output: realtime.RealtimeAudioConfigOutputParam{
				Format: realtime.RealtimeAudioFormatsUnionParam{
					OfAudioPCMU: &realtime.RealtimeAudioFormatsAudioPCMUParam{
						Type: "audio/pcmu",
					},
				},
				Voice: realtime.RealtimeAudioConfigOutputVoice(cfg.OpenAIVoice),
			},
		},
		Tools: realtime.RealtimeToolsConfigParam{
			{
				OfFunction: &realtime.RealtimeFunctionToolParam{
					Type:        realtime.RealtimeFunctionToolTypeFunction,
					Name:        openai.String("capture_lead"),
					Description: openai.String("Capture the lead details when the name and either email or phone are provided. Ask for clarification if missing or unclear, and confirm spelling or number."),
					Parameters: map[string]any{
						"type": "object",
						"properties": map[string]any{
							"name": map[string]any{
								"type":        "string",
								"description": "Full name of the responsible person.",
							},
							"email": map[string]any{
								"type":        "string",
								"description": "Email address of the responsible person.",
							},
							"phone": map[string]any{
								"type":        "string",
								"description": "Phone number of the responsible person, if email is unavailable.",
							},
						},
						"required": []string{"name"},
					},
				},
			},
		},
	}

	return map[string]any{
		"type":    "session.update",
		"session": session,
	}
}

func InitialResponse(cfg config.Config) map[string]any {
	return map[string]any{
		"type": "response.create",
		"response": map[string]any{
			"instructions": cfg.AgentInstructions,
			"input": []map[string]any{
				{
					"type": "message",
					"role": "user",
					"content": []map[string]any{
						{
							"type": "input_text",
							"text": cfg.AgentGreeting,
						},
					},
				},
			},
		},
	}
}

func FunctionCallOutput(callID, output string) map[string]any {
	return map[string]any{
		"type": "conversation.item.create",
		"item": map[string]any{
			"type":    "function_call_output",
			"call_id": callID,
			"output":  output,
		},
	}
}

func AudioAppend(payload string) map[string]any {
	return map[string]any{
		"type":  "input_audio_buffer.append",
		"audio": payload,
	}
}
