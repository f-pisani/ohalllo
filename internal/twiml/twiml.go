package twiml

import "fmt"

// OutboundStreamXML returns the TwiML to connect an outbound call to a Media Stream.
func OutboundStreamXML(wsURL string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<Response>
  <Connect>
    <Stream url="%s" />
  </Connect>
</Response>`, wsURL)
}
