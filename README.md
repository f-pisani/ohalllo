# ohalllo

Outbound AI calling test harness in Go (Twilio + OpenAI Realtime).

Goal: place outbound calls, run a voice agent, and extract structured data from the conversation.

## What this project does
- Places outbound calls with Twilio (`cmd/dial`)
- Exposes TwiML + media WebSocket server (`cmd/server`)
- Bridges Twilio Media Streams with OpenAI Realtime
- Captures structured data via a configured tool
- Stores transcripts + assistant audio for debugging

## Architecture

```mermaid
flowchart LR
    D[Dial CLI cmd/dial] --> T[(Twilio Voice API)]
    T --> C[Outbound Call]
    T --> W[/GET /twiml/outbound/]
    W --> S[Go Server cmd/server]
    T --> M[wss /twilio/stream]
    M --> S
    S <--> O[OpenAI Realtime WS]
    S --> L[(leads.jsonl)]
    S --> TR[(transcripts/*.jsonl)]
    S --> R[(recordings/*.pcmu)]
```

```mermaid
sequenceDiagram
    participant Dial as cmd/dial
    participant Twilio
    participant Server as cmd/server
    participant OpenAI as Realtime API
    participant Callee as Person called

    Dial->>Twilio: Create outbound call (To, From, Url)
    Twilio->>Server: GET /twiml/outbound
    Server-->>Twilio: TwiML with wss://.../twilio/stream
    Twilio->>Server: WS connect + start + media frames
    Server->>OpenAI: session.update + input_audio_buffer.append
    OpenAI-->>Server: response.output_audio.delta + transcripts
    Server-->>Twilio: media frames (assistant audio)
    Twilio-->>Callee: plays assistant voice
    Server->>Server: persist data/transcripts/recordings
```

## Prerequisites
- Go `>= 1.22`
- Twilio account + voice-enabled number
- OpenAI API key with Realtime access
- Public HTTPS tunnel to local `:8080` (ngrok, cloudflared, etc.)

## Runbook (ordered)

### 1) Configure environment
```bash
cp .env.example .env
```

Set required keys in `.env`:
- `OPENAI_API_KEY`
- `TWILIO_ACCOUNT_SID`
- `TWILIO_AUTH_TOKEN`
- `TWILIO_FROM_NUMBER`

### 2) Expose local `8080` so Twilio can reach it
Twilio must access your app from the public internet for:
- `/twiml/outbound` (HTTP)
- `/twilio/stream` (WebSocket)

Start ngrok:
```bash
ngrok http 8080
```

Set `.env`:
```bash
PUBLIC_BASE_URL=https://<your-subdomain>.ngrok-free.app
```

### 3) Start server
```bash
go run ./cmd/server
```

### 4) Smoke-check public endpoints
```bash
curl -s https://<your-public-url>/healthz
curl -s https://<your-public-url>/twiml/outbound
```

Expected TwiML should include:
```xml
<Stream url="wss://<your-public-url>/twilio/stream" />
```

### 5) Place outbound call
```bash
go run ./cmd/dial --to +33XXXXXXXXX
```

If Twilio trial account is used, complete the trial call confirmation flow when prompted.

## Command cookbook

Run tests:
```bash
go test ./...
```

Run server + keep logs:
```bash
go run ./cmd/server | tee server.log
```

Dial custom target:
```bash
go run ./cmd/dial --to +33123456789
```

Dial with custom TwiML URL (advanced):
```bash
go run ./cmd/dial --to +33123456789 --twiml-url https://example.com/my-twiml.xml
```

## Outputs and artifacts

### Data Output (`leads.jsonl`)
One JSON per captured data item:
- `name` (required)
- `email` (optional)
- `phone` (optional)
- `call_sid`
- `captured_at`

### Transcripts (`transcripts/<callSid>.jsonl`)
Event-like JSONL stream for caller + assistant utterances.

Example:
```json
{"call_sid":"CA...","role":"assistant","text":"Bonjour...","event_type":"response.output_audio_transcript.done"}
{"call_sid":"CA...","role":"caller","text":"Oui, c'est bien nous.","event_type":"conversation.item.input_audio_transcription.completed"}
```

### Audio recordings (`recordings/<callSid>_assistant.pcmu`)
Assistant output audio in raw G.711 mu-law (`audio/pcmu`, 8kHz, mono).

## Audio playback and conversion

Play raw `.pcmu` directly:
```bash
ffplay -f mulaw -ar 8000 -ac 1 recordings/<callSid>_assistant.pcmu
```

Convert `.pcmu` to `.wav` (ffmpeg):
```bash
ffmpeg -f mulaw -ar 8000 -ac 1 -i recordings/<callSid>_assistant.pcmu recordings/<callSid>_assistant.wav
```

Convert `.pcmu` to `.wav` (sox):
```bash
sox -t ul -r 8000 -c 1 recordings/<callSid>_assistant.pcmu recordings/<callSid>_assistant.wav
```

## Event stream model (SSE-style mental model)
Treat runtime as an event pipeline:
1. Twilio sends call stream events (`connected`, `start`, `media`, `stop`)
2. Server forwards caller audio chunks to OpenAI
3. OpenAI emits assistant audio + transcript events
4. Server forwards assistant audio to Twilio and persists artifacts
5. On tool call completion, server appends lead JSON entry

## Main env flags
- `OPENAI_REALTIME_MODEL` (default `gpt-realtime`)
- `OPENAI_VOICE` (default `marin`)
- `AGENT_INSTRUCTIONS`, `AGENT_GREETING`
- `ENABLE_TRANSCRIPTION=true|false`
- `TRANSCRIPTION_MODEL=whisper-1`
- `SAVE_TRANSCRIPTS=true|false`
- `SAVE_AUDIO=true|false`
- `TRANSCRIPTS_DIR=./transcripts`
- `RECORDINGS_DIR=./recordings`
- `LEADS_FILE=./leads.jsonl`

## Notes
- This is intentionally a test harness, not production telephony infrastructure.
- Ensure legal compliance for outbound calling, recording, and disclosure rules in your jurisdiction.
