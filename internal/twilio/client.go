package twilio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const callCreateEndpoint = "https://api.twilio.com/2010-04-01/Accounts/%s/Calls.json"

// Client is a minimal Twilio REST client.
type Client struct {
	AccountSID string
	AuthToken  string
	HTTP       *http.Client
}

func NewClient(accountSID, authToken string) *Client {
	return &Client{
		AccountSID: accountSID,
		AuthToken:  authToken,
		HTTP: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// CallResponse captures a subset of Twilio's call response fields.
type CallResponse struct {
	SID    string `json:"sid"`
	Status string `json:"status"`
	To     string `json:"to"`
	From   string `json:"from"`
	URI    string `json:"uri"`
}

func (c *Client) CreateCall(ctx context.Context, from, to, twimlURL string) (CallResponse, error) {
	form := url.Values{}
	form.Set("To", to)
	form.Set("From", from)
	form.Set("Url", twimlURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf(callCreateEndpoint, c.AccountSID), strings.NewReader(form.Encode()))
	if err != nil {
		return CallResponse{}, err
	}
	req.SetBasicAuth(c.AccountSID, c.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return CallResponse{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return CallResponse{}, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CallResponse{}, fmt.Errorf("twilio call create failed: %s", strings.TrimSpace(string(body)))
	}

	var parsed CallResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return CallResponse{}, err
	}

	return parsed, nil
}
