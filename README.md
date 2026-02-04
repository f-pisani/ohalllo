# Realtime outbound lead capture (Go + OpenAI Realtime + Twilio)

This is a minimal Go bridge that places outbound calls with Twilio and streams audio to/from OpenAI Realtime. The agent introduces itself as a commercial agent, then collects a name and either email or phone for a follow-up call. Captured leads are appended to `leads.jsonl`.

## What it does
- Places an outbound call to a target number
- Streams audio both ways between Twilio Media Streams and OpenAI Realtime
- Uses a function tool (`capture_lead`) to capture name/email or phone and writes to `LEADS_FILE`

## Quick start
1. Create a public HTTPS URL for this server (e.g. ngrok, Cloudflare Tunnel) and set it in `PUBLIC_BASE_URL`.
2. Copy `.env.example` to `.env` and fill in your values (the apps load `.env` automatically).
3. Run the server:

```bash
go run ./cmd/server
```

4. Place a test call:

```bash
go run ./cmd/dial --to +15551234567
```

The agent should greet the callee and ask for name and email or phone. Captured leads are written to `LEADS_FILE` (default: `./leads.jsonl`).

## Configuration
Key environment variables:
- `PUBLIC_BASE_URL` (required): your public HTTPS base URL, used for Twilio webhooks
- `OPENAI_API_KEY` (required)
- `OPENAI_REALTIME_MODEL` (default: `gpt-realtime`)
- `OPENAI_VOICE` (default: `marin`)
- `AGENT_INSTRUCTIONS`: full system prompt for the agent
- `AGENT_GREETING`: short instruction to trigger the first greeting
- `LEADS_FILE`: where JSONL leads are appended
- `TRANSCRIPTS_DIR`: directory for transcript JSONL files (per call)
- `RECORDINGS_DIR`: directory for agent audio output (pcmu)
- `SAVE_TRANSCRIPTS`: enable transcript capture (default: true)
- `SAVE_AUDIO`: enable saving OpenAI audio output (default: true)
- `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_FROM_NUMBER`: required for outbound calls

Optional:
- `ENABLE_TRANSCRIPTION=true` to enable audio transcription events
- `TRANSCRIPTION_MODEL` (default: `whisper-1`)

## Notes
- Audio is streamed in G.711 mu-law (`audio/pcmu`) to match Twilio Media Streams.
- For compliance, ensure you follow local laws around phone calls and disclosures.

## Files
- `cmd/server`: HTTP + WebSocket server for Twilio and OpenAI Realtime
- `cmd/dial`: simple CLI to place outbound calls via Twilio
- `leads.jsonl`: appended when a lead is captured
