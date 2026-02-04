package bridge

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"ohalllo/internal/config"
	"ohalllo/internal/openai"
)

type Bridge struct {
	cfg        config.Config
	logger     *log.Logger
	twilioConn *websocket.Conn
	openaiConn *websocket.Conn

	mu        sync.RWMutex
	streamSid string
	callSid   string

	streamReady  chan struct{}
	sessionReady chan struct{}
	streamOnce   sync.Once
	sessionOnce  sync.Once
	updateOnce   sync.Once
	initialOnce  sync.Once
	closeOnce    sync.Once

	openaiWriteMu sync.Mutex
	twilioWriteMu sync.Mutex

	funcArgsMu sync.Mutex
	funcArgs   map[string]*strings.Builder

	leadsMu sync.Mutex

	transcriptMu sync.Mutex
	audioMu      sync.Mutex
	dirOnce      sync.Once
}

func New(cfg config.Config, twilioConn, openaiConn *websocket.Conn, logger *log.Logger) *Bridge {
	return &Bridge{
		cfg:          cfg,
		logger:       logger,
		twilioConn:   twilioConn,
		openaiConn:   openaiConn,
		streamReady:  make(chan struct{}),
		sessionReady: make(chan struct{}),
		funcArgs:     make(map[string]*strings.Builder),
	}
}

func (b *Bridge) Run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errCh := make(chan error, 2)
	go b.readTwilio(ctx, errCh)
	go b.readOpenAI(ctx, errCh)

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil {
			b.logger.Printf("bridge stopped: %v", err)
		}
	}

	cancel()
	b.close()
}

func (b *Bridge) close() {
	b.closeOnce.Do(func() {
		_ = b.twilioConn.Close()
		_ = b.openaiConn.Close()
	})
}

type twilioMessage struct {
	Event     string        `json:"event"`
	StreamSid string        `json:"streamSid,omitempty"`
	Start     *twilioStart  `json:"start,omitempty"`
	Media     *twilioMedia  `json:"media,omitempty"`
	Stop      *twilioStop   `json:"stop,omitempty"`
	Connected *twilioConned `json:"connected,omitempty"`
}

type twilioStart struct {
	StreamSid  string `json:"streamSid"`
	CallSid    string `json:"callSid"`
	AccountSid string `json:"accountSid"`
}

type twilioMedia struct {
	Track   string `json:"track"`
	Payload string `json:"payload"`
}

type twilioStop struct {
	CallSid string `json:"callSid"`
}

type twilioConned struct {
	Protocol string `json:"protocol"`
	Version  string `json:"version"`
}

func (b *Bridge) readTwilio(ctx context.Context, errCh chan<- error) {
	for {
		_, msg, err := b.twilioConn.ReadMessage()
		if err != nil {
			errCh <- err
			return
		}

		var evt twilioMessage
		if err := json.Unmarshal(msg, &evt); err != nil {
			b.logger.Printf("twilio decode error: %v", err)
			continue
		}

		switch evt.Event {
		case "connected":
			b.logger.Printf("twilio connected: %s", evt.StreamSid)
		case "start":
			if evt.Start != nil {
				b.setStream(evt.Start.StreamSid, evt.Start.CallSid)
				b.logger.Printf("twilio start: stream=%s call=%s", evt.Start.StreamSid, evt.Start.CallSid)
			}
		case "media":
			if evt.Media == nil || evt.Media.Payload == "" {
				continue
			}
			if err := b.sendOpenAI(openai.AudioAppend(evt.Media.Payload)); err != nil {
				errCh <- err
				return
			}
		case "stop":
			b.logger.Printf("twilio stop: stream=%s", evt.StreamSid)
			errCh <- context.Canceled
			return
		default:
			// ignore
		}

		select {
		case <-ctx.Done():
			return
		default:
		}
	}
}

type openAIEnvelope struct {
	Type string `json:"type"`
}

type openAIOutputAudioDelta struct {
	Type  string `json:"type"`
	Delta string `json:"delta"`
}

type openAIOutputAudioTranscriptDone struct {
	Type         string `json:"type"`
	Transcript   string `json:"transcript"`
	ResponseID   string `json:"response_id"`
	ItemID       string `json:"item_id"`
	OutputIndex  int    `json:"output_index"`
	ContentIndex int    `json:"content_index"`
}

type openAIInputAudioTranscriptionCompleted struct {
	Type         string `json:"type"`
	Transcript   string `json:"transcript"`
	ItemID       string `json:"item_id"`
	ContentIndex int    `json:"content_index"`
}

type openAIFunctionCallDelta struct {
	Type   string `json:"type"`
	CallID string `json:"call_id"`
	Delta  string `json:"delta"`
}

type openAIFunctionCallDone struct {
	Type      string `json:"type"`
	CallID    string `json:"call_id"`
	Arguments string `json:"arguments"`
}

type openAIError struct {
	Type  string `json:"type"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (b *Bridge) readOpenAI(ctx context.Context, errCh chan<- error) {
	for {
		_, msg, err := b.openaiConn.ReadMessage()
		if err != nil {
			errCh <- err
			return
		}

		var env openAIEnvelope
		if err := json.Unmarshal(msg, &env); err != nil {
			b.logger.Printf("openai decode error: %v", err)
			continue
		}

		switch env.Type {
		case "session.created":
			b.updateOnce.Do(func() {
				if err := b.sendOpenAI(openai.SessionUpdate(b.cfg)); err != nil {
					errCh <- err
				}
			})
		case "session.updated":
			b.sessionOnce.Do(func() {
				close(b.sessionReady)
				b.maybeSendInitialResponse(errCh)
			})
		case "response.output_audio.delta":
			var delta openAIOutputAudioDelta
			if err := json.Unmarshal(msg, &delta); err != nil {
				b.logger.Printf("openai audio delta decode error: %v", err)
				continue
			}
			b.appendAudio(delta.Delta)
			if err := b.sendTwilioAudio(ctx, delta.Delta); err != nil {
				errCh <- err
				return
			}
		case "response.output_audio_transcript.done":
			var done openAIOutputAudioTranscriptDone
			if err := json.Unmarshal(msg, &done); err != nil {
				b.logger.Printf("openai audio transcript done decode error: %v", err)
				continue
			}
			if done.Transcript != "" {
				b.appendTranscript("assistant", done.Transcript, done.Type, done.ItemID, done.ResponseID)
			}
		case "conversation.item.input_audio_transcription.completed":
			var completed openAIInputAudioTranscriptionCompleted
			if err := json.Unmarshal(msg, &completed); err != nil {
				b.logger.Printf("openai input transcription decode error: %v", err)
				continue
			}
			if completed.Transcript != "" {
				b.appendTranscript("caller", completed.Transcript, completed.Type, completed.ItemID, "")
			}
		case "input_audio_buffer.speech_started":
			if err := b.sendTwilioClear(ctx); err != nil {
				b.logger.Printf("twilio clear failed: %v", err)
			}
		case "response.function_call_arguments.delta":
			var delta openAIFunctionCallDelta
			if err := json.Unmarshal(msg, &delta); err != nil {
				b.logger.Printf("openai function delta decode error: %v", err)
				continue
			}
			b.appendFunctionArgs(delta.CallID, delta.Delta)
		case "response.function_call_arguments.done":
			var done openAIFunctionCallDone
			if err := json.Unmarshal(msg, &done); err != nil {
				b.logger.Printf("openai function done decode error: %v", err)
				continue
			}
			b.handleFunctionCallDone(done.CallID, done.Arguments)
		case "error":
			var errEvt openAIError
			if err := json.Unmarshal(msg, &errEvt); err != nil {
				b.logger.Printf("openai error decode error: %v", err)
				continue
			}
			b.logger.Printf("openai error: %s", errEvt.Error.Message)
		default:
			// ignore
		}

		select {
		case <-ctx.Done():
			return
		default:
		}
	}
}

func (b *Bridge) setStream(streamSid, callSid string) {
	b.mu.Lock()
	b.streamSid = streamSid
	b.callSid = callSid
	b.mu.Unlock()

	b.ensureDirs()

	b.streamOnce.Do(func() {
		close(b.streamReady)
		b.maybeSendInitialResponse(nil)
	})
}

func (b *Bridge) maybeSendInitialResponse(errCh chan<- error) {
	if !b.isReady(b.streamReady) || !b.isReady(b.sessionReady) {
		return
	}

	b.initialOnce.Do(func() {
		if err := b.sendOpenAI(openai.InitialResponse(b.cfg)); err != nil {
			if errCh != nil {
				errCh <- err
			} else {
				b.logger.Printf("openai initial response failed: %v", err)
			}
		}
	})
}

func (b *Bridge) isReady(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func (b *Bridge) sendOpenAI(payload map[string]any) error {
	b.openaiWriteMu.Lock()
	defer b.openaiWriteMu.Unlock()
	return b.openaiConn.WriteJSON(payload)
}

func (b *Bridge) sendTwilioAudio(ctx context.Context, payload string) error {
	if err := b.waitForStream(ctx); err != nil {
		return err
	}

	streamSid := b.getStreamSid()
	msg := map[string]any{
		"event":     "media",
		"streamSid": streamSid,
		"media": map[string]any{
			"payload": payload,
		},
	}

	b.twilioWriteMu.Lock()
	defer b.twilioWriteMu.Unlock()
	return b.twilioConn.WriteJSON(msg)
}

func (b *Bridge) sendTwilioClear(ctx context.Context) error {
	if err := b.waitForStream(ctx); err != nil {
		return err
	}

	streamSid := b.getStreamSid()
	msg := map[string]any{
		"event":     "clear",
		"streamSid": streamSid,
	}

	b.twilioWriteMu.Lock()
	defer b.twilioWriteMu.Unlock()
	return b.twilioConn.WriteJSON(msg)
}

func (b *Bridge) waitForStream(ctx context.Context) error {
	select {
	case <-b.streamReady:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Bridge) getStreamSid() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.streamSid
}

func (b *Bridge) appendFunctionArgs(callID, delta string) {
	if callID == "" || delta == "" {
		return
	}
	b.funcArgsMu.Lock()
	defer b.funcArgsMu.Unlock()
	builder, ok := b.funcArgs[callID]
	if !ok {
		builder = &strings.Builder{}
		b.funcArgs[callID] = builder
	}
	builder.WriteString(delta)
}

type Lead struct {
	Name       string    `json:"name"`
	Email      string    `json:"email,omitempty"`
	Phone      string    `json:"phone,omitempty"`
	CallSID    string    `json:"call_sid"`
	CapturedAt time.Time `json:"captured_at"`
}

func (b *Bridge) handleFunctionCallDone(callID, arguments string) {
	if arguments == "" {
		b.funcArgsMu.Lock()
		if builder, ok := b.funcArgs[callID]; ok {
			arguments = builder.String()
		}
		b.funcArgsMu.Unlock()
	}

	if callID != "" {
		b.funcArgsMu.Lock()
		delete(b.funcArgs, callID)
		b.funcArgsMu.Unlock()
	}

	if arguments == "" {
		b.logger.Printf("function call %s had empty arguments", callID)
		return
	}

	var lead Lead
	if err := json.Unmarshal([]byte(arguments), &lead); err != nil {
		b.logger.Printf("lead parse error: %v", err)
		return
	}

	missing := b.validateLead(lead)
	if len(missing) > 0 {
		payload, err := json.Marshal(map[string]any{
			"status":  "missing_fields",
			"missing": missing,
		})
		if err != nil {
			b.logger.Printf("lead missing payload error: %v", err)
			return
		}
		if err := b.sendOpenAI(openai.FunctionCallOutput(callID, string(payload))); err != nil {
			b.logger.Printf("openai function output failed: %v", err)
		}
		return
	}

	lead.CallSID = b.getCallSid()
	lead.CapturedAt = time.Now().UTC()

	if err := b.appendLead(lead); err != nil {
		b.logger.Printf("lead write error: %v", err)
	} else {
		b.logger.Printf("lead captured: %s <%s> %s", lead.Name, lead.Email, lead.Phone)
	}

	payload, err := json.Marshal(map[string]any{
		"status": "captured",
	})
	if err != nil {
		b.logger.Printf("lead captured payload error: %v", err)
		return
	}
	if err := b.sendOpenAI(openai.FunctionCallOutput(callID, string(payload))); err != nil {
		b.logger.Printf("openai function output failed: %v", err)
	}
}

func (b *Bridge) validateLead(lead Lead) []string {
	var missing []string
	if strings.TrimSpace(lead.Name) == "" {
		missing = append(missing, "name")
	}
	if strings.TrimSpace(lead.Email) == "" && strings.TrimSpace(lead.Phone) == "" {
		missing = append(missing, "email_or_phone")
	}
	return missing
}

func (b *Bridge) appendLead(lead Lead) error {
	b.leadsMu.Lock()
	defer b.leadsMu.Unlock()

	file, err := os.OpenFile(b.cfg.LeadsFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	return encoder.Encode(lead)
}

func (b *Bridge) getCallSid() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.callSid
}

type TranscriptEntry struct {
	CallSID    string    `json:"call_sid"`
	StreamSID  string    `json:"stream_sid,omitempty"`
	Role       string    `json:"role"`
	Text       string    `json:"text"`
	EventType  string    `json:"event_type"`
	ItemID     string    `json:"item_id,omitempty"`
	ResponseID string    `json:"response_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

func (b *Bridge) ensureDirs() {
	b.dirOnce.Do(func() {
		if b.cfg.SaveTranscripts && b.cfg.TranscriptsDir != "" {
			if err := os.MkdirAll(b.cfg.TranscriptsDir, 0o755); err != nil {
				b.logger.Printf("transcripts dir error: %v", err)
			}
		}
		if b.cfg.SaveAudio && b.cfg.RecordingsDir != "" {
			if err := os.MkdirAll(b.cfg.RecordingsDir, 0o755); err != nil {
				b.logger.Printf("recordings dir error: %v", err)
			}
		}
	})
}

func (b *Bridge) appendTranscript(role, text, eventType, itemID, responseID string) {
	if !b.cfg.SaveTranscripts || b.cfg.TranscriptsDir == "" {
		return
	}
	b.ensureDirs()

	entry := TranscriptEntry{
		CallSID:    b.getCallSid(),
		StreamSID:  b.getStreamSid(),
		Role:       role,
		Text:       text,
		EventType:  eventType,
		ItemID:     itemID,
		ResponseID: responseID,
		CreatedAt:  time.Now().UTC(),
	}

	callSID := entry.CallSID
	if callSID == "" {
		callSID = entry.StreamSID
	}
	if callSID == "" {
		callSID = "unknown"
	}
	path := filepath.Join(b.cfg.TranscriptsDir, fmt.Sprintf("%s.jsonl", callSID))
	b.transcriptMu.Lock()
	defer b.transcriptMu.Unlock()

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		b.logger.Printf("transcript open error: %v", err)
		return
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	if err := encoder.Encode(entry); err != nil {
		b.logger.Printf("transcript write error: %v", err)
	}
}

func (b *Bridge) appendAudio(payload string) {
	if !b.cfg.SaveAudio || b.cfg.RecordingsDir == "" || payload == "" {
		return
	}
	b.ensureDirs()

	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		b.logger.Printf("audio decode error: %v", err)
		return
	}

	callSID := b.getCallSid()
	if callSID == "" {
		callSID = "unknown"
	}
	path := filepath.Join(b.cfg.RecordingsDir, fmt.Sprintf("%s_assistant.pcmu", callSID))

	b.audioMu.Lock()
	defer b.audioMu.Unlock()

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		b.logger.Printf("audio open error: %v", err)
		return
	}
	defer file.Close()

	if _, err := file.Write(data); err != nil {
		b.logger.Printf("audio write error: %v", err)
	}
}
