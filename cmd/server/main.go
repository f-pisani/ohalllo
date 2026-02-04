package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"

	"ohalllo/internal/bridge"
	"ohalllo/internal/config"
	"ohalllo/internal/openai"
	"ohalllo/internal/twiml"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	logger := log.New(os.Stdout, "[server] ", log.LstdFlags|log.Lmicroseconds)

	if cfg.PublicBaseURL == "" {
		logger.Fatal("PUBLIC_BASE_URL is required")
	}
	if cfg.OpenAIAPIKey == "" {
		logger.Fatal("OPENAI_API_KEY is required")
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mux.HandleFunc("/twiml/outbound", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		wsBase := cfg.PublicBaseURL
		if strings.HasPrefix(wsBase, "https://") {
			wsBase = "wss://" + strings.TrimPrefix(wsBase, "https://")
		} else if strings.HasPrefix(wsBase, "http://") {
			wsBase = "ws://" + strings.TrimPrefix(wsBase, "http://")
		}

		wsURL := wsBase + "/twilio/stream"
		payload := twiml.OutboundStreamXML(wsURL)

		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(payload))
	})

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}

	mux.HandleFunc("/twilio/stream", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			logger.Printf("twilio ws upgrade failed: %v", err)
			return
		}

		openaiConn, _, err := openai.Dial(r.Context(), cfg.OpenAIAPIKey, cfg.OpenAIRealtimeModel)
		if err != nil {
			logger.Printf("openai ws dial failed: %v", err)
			_ = conn.Close()
			return
		}

		bridge := bridge.New(cfg, conn, openaiConn, logger)
		bridge.Run(r.Context())
	})

	addr := ":" + cfg.Port
	logger.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		logger.Fatal(err)
	}
}
