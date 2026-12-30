package integration

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPasswordResetFullFlow(t *testing.T) {
	_, cleanup := StartServer(t)
	t.Cleanup(cleanup)

	// Register a fresh user and trigger forgot-password for that email
	_, email, _, _ := RegisterUserAndToken(t)

	payload := map[string]string{"email": email}
	pb, _ := json.Marshal(payload)
	resp, _ := AuthRequest(t, "", "POST", testServerAPIBaseURL()+"/auth/forgot-password", pb)
	if resp.StatusCode != 200 {
		t.Fatalf("forgot-password failed status=%d", resp.StatusCode)
	}

	// Retrieve the reset email, polling briefly for mock-email persistence.
	token := ""
	resetRe := regexp.MustCompile(`new-password(?:\?token=|/)([A-Za-z0-9\-\._~%]+)`)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, respBody := AuthRequest(t, "", "GET", testServerAPIBaseURL()+"/emails/latest-emails", nil)
		if resp.StatusCode == 200 {
			var parsed map[string]interface{}
			if err := json.Unmarshal(respBody, &parsed); err == nil {
				if data, ok := parsed["data"].([]interface{}); ok {
					for i := len(data) - 1; i >= 0; i-- {
						emailRecord, ok := data[i].(map[string]interface{})
						if !ok {
							continue
						}
						if recipient, _ := emailRecord["to"].(string); recipient != "" && !strings.EqualFold(recipient, email) {
							continue
						}
						emailHTML, _ := emailRecord["html"].(string)
						emailHTML = html.UnescapeString(emailHTML)
						if m := resetRe.FindStringSubmatch(emailHTML); len(m) >= 2 {
							token = m[1]
							break
						}
					}
				}
			}
		}
		if token != "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if token == "" {
		t.Fatalf("reset token not found in email html")
	}

	// Reset password using token
	newPw := map[string]string{"new_password": "NewPass!234"}
	nb, _ := json.Marshal(newPw)
	resetURL := testServerAPIBaseURL() + "/auth/new-password/" + token
	resp, _ = AuthRequest(t, "", "POST", resetURL, nb)
	if resp.StatusCode != 200 {
		t.Fatalf("reset password failed status=%d", resp.StatusCode)
	}

	// Login with new password
	login := map[string]string{"email": email, "password": "NewPass!234"}
	lb, _ := json.Marshal(login)
	resp, _ = AuthRequest(t, "", "POST", testServerAPIBaseURL()+"/auth/login", lb)
	if resp.StatusCode != 200 {
		t.Fatalf("login failed status=%d", resp.StatusCode)
	}
}
