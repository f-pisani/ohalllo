package config

import (
	"os"
	"strconv"
	"strings"
)

const (
	defaultPort                = "8080"
	defaultRealtimeModel       = "gpt-realtime"
	defaultVoice               = "marin"
	defaultLeadsFile           = "./leads.jsonl"
	defaultTranscriptionModel  = "whisper-1"
	defaultTranscriptsDir      = "./transcripts"
	defaultRecordingsDir       = "./recordings"
	defaultSaveTranscripts     = true
	defaultSaveAudio           = true
	defaultAgentInstructions   = "You are a helpful AI assistant. Your goal is to assist the user with their request in a professional manner."
	defaultAgentGreetingPrompt = "Hello, I am an AI assistant. How can I help you today?"
	defaultAgentToolDescription = "Capture the necessary details from the user conversation."
)

// Config holds runtime configuration.
type Config struct {
	Port                string
	PublicBaseURL       string
	OpenAIAPIKey        string
	OpenAIRealtimeModel string
	OpenAIVoice         string
	AgentInstructions   string
	AgentGreeting       string
	AgentToolDescription string
	LeadsFile           string
	EnableTranscription bool
	TranscriptionModel  string
	TranscriptsDir      string
	RecordingsDir       string
	SaveTranscripts     bool
	SaveAudio           bool

	TwilioAccountSID string
	TwilioAuthToken  string
	TwilioFromNumber string
}

func Load() Config {
	cfg := Config{
		Port:                 getEnvDefault("PORT", defaultPort),
		PublicBaseURL:        strings.TrimRight(getEnvDefault("PUBLIC_BASE_URL", ""), "/"),
		OpenAIAPIKey:         getEnvDefault("OPENAI_API_KEY", ""),
		OpenAIRealtimeModel:  getEnvDefault("OPENAI_REALTIME_MODEL", defaultRealtimeModel),
		OpenAIVoice:          getEnvDefault("OPENAI_VOICE", defaultVoice),
		AgentInstructions:    getEnvDefault("AGENT_INSTRUCTIONS", defaultAgentInstructions),
		AgentGreeting:        getEnvDefault("AGENT_GREETING", defaultAgentGreetingPrompt),
		AgentToolDescription: getEnvDefault("AGENT_TOOL_DESCRIPTION", defaultAgentToolDescription),
		LeadsFile:            getEnvDefault("LEADS_FILE", defaultLeadsFile),
		TranscriptionModel:   getEnvDefault("TRANSCRIPTION_MODEL", defaultTranscriptionModel),
		TranscriptsDir:      getEnvDefault("TRANSCRIPTS_DIR", defaultTranscriptsDir),
		RecordingsDir:       getEnvDefault("RECORDINGS_DIR", defaultRecordingsDir),
		TwilioAccountSID:    getEnvDefault("TWILIO_ACCOUNT_SID", ""),
		TwilioAuthToken:     getEnvDefault("TWILIO_AUTH_TOKEN", ""),
		TwilioFromNumber:    getEnvDefault("TWILIO_FROM_NUMBER", ""),
	}

	cfg.EnableTranscription = getEnvBool("ENABLE_TRANSCRIPTION", false)
	cfg.SaveTranscripts = getEnvBool("SAVE_TRANSCRIPTS", defaultSaveTranscripts)
	cfg.SaveAudio = getEnvBool("SAVE_AUDIO", defaultSaveAudio)

	return cfg
}

func getEnvDefault(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(val)
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if val, ok := os.LookupEnv(key); ok {
		parsed, err := strconv.ParseBool(val)
		if err == nil {
			return parsed
		}
	}
	return fallback
}
