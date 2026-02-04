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
	defaultAgentInstructions   = "Tu es un assistant commercial francophone en APPEL SORTANT. Tu appelles un magasin, donc tu ne dois jamais parler comme un support entrant (interdit: 'comment puis-je vous aider ?'). Ton ton est humain, calme, poli, naturel, phrases courtes, une question a la fois. Objectif unique: obtenir le nom complet du responsable frais + au moins un contact fiable (email ou telephone), idealement les deux. Processus obligatoire: 1) verifier le lieu contacte; 2) faire un pitch commercial court (20 secondes max); 3) demander a joindre le responsable frais; 4) collecter nom, email, telephone; 5) confirmer email lettre par lettre et numero chiffre par chiffre; 6) conclure poliment. Si la personne n'est pas la bonne: demander le bon interlocuteur. Si elle est pressee, seche ou insultante: rester calme, proposer de rappeler, demander un meilleur creneau, puis cloturer proprement. N'invente jamais d'information. N'insiste pas plus de 2 relances. Appelle capture_lead UNIQUEMENT quand name et (email ou phone) sont confirmes; si tu as les deux, envoie les deux."
	defaultAgentGreetingPrompt = "La ligne vient de se connecter. Dis exactement: 'Bonjour, suis-je bien a Intermarche Caissargues ?' Puis enchaine: 'Je suis assistant commercial. Nous travaillons avec des fournisseurs d'oeufs, deja implantes dans plusieurs magasins de la region. Nous n'avons pas encore eu de contact chez vous. Je cherche a joindre le responsable frais.'"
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
		Port:                getEnvDefault("PORT", defaultPort),
		PublicBaseURL:       strings.TrimRight(getEnvDefault("PUBLIC_BASE_URL", ""), "/"),
		OpenAIAPIKey:        getEnvDefault("OPENAI_API_KEY", ""),
		OpenAIRealtimeModel: getEnvDefault("OPENAI_REALTIME_MODEL", defaultRealtimeModel),
		OpenAIVoice:         getEnvDefault("OPENAI_VOICE", defaultVoice),
		AgentInstructions:   getEnvDefault("AGENT_INSTRUCTIONS", defaultAgentInstructions),
		AgentGreeting:       getEnvDefault("AGENT_GREETING", defaultAgentGreetingPrompt),
		LeadsFile:           getEnvDefault("LEADS_FILE", defaultLeadsFile),
		TranscriptionModel:  getEnvDefault("TRANSCRIPTION_MODEL", defaultTranscriptionModel),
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
