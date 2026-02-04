package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"

	"ohalllo/internal/config"
	"ohalllo/internal/twilio"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()

	to := flag.String("to", "", "Destination phone number in E.164 format")
	twimlURL := flag.String("twiml-url", "", "Override TwiML URL (defaults to PUBLIC_BASE_URL + /twiml/outbound)")
	flag.Parse()

	logger := log.New(os.Stdout, "[dial] ", log.LstdFlags|log.Lmicroseconds)

	if *to == "" {
		logger.Fatal("--to is required")
	}
	if cfg.TwilioAccountSID == "" || cfg.TwilioAuthToken == "" || cfg.TwilioFromNumber == "" {
		logger.Fatal("TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN, and TWILIO_FROM_NUMBER are required")
	}

	url := *twimlURL
	if url == "" {
		if cfg.PublicBaseURL == "" {
			logger.Fatal("PUBLIC_BASE_URL is required when --twiml-url is not set")
		}
		url = cfg.PublicBaseURL + "/twiml/outbound"
	}

	client := twilio.NewClient(cfg.TwilioAccountSID, cfg.TwilioAuthToken)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	resp, err := client.CreateCall(ctx, cfg.TwilioFromNumber, *to, url)
	if err != nil {
		logger.Fatalf("call failed: %v", err)
	}

	logger.Printf("call started: sid=%s status=%s to=%s", resp.SID, resp.Status, resp.To)
}
