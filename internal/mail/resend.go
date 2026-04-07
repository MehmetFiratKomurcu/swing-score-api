package mail

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	APIKey string
	HTTP   *http.Client
}

func (c *Client) SendHTML(to []string, subject, html string, from string) error {
	if c.APIKey == "" {
		return fmt.Errorf("resend API key is not configured")
	}
	if from == "" {
		return fmt.Errorf("mail from address is not configured")
	}
	body := map[string]interface{}{
		"from":    from,
		"to":      to,
		"subject": subject,
		"html":    html,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		return fmt.Errorf("resend: %s: %s", res.Status, buf.String())
	}
	return nil
}
