package services

import (
	"strings"
	"testing"
)

func TestComposeMessageWithLogoAttachment(t *testing.T) {
	service := &EmailService{}
	message := service.composeMessageWithAttachments(
		"client@example.com",
		"Logo test",
		`<img src="cid:organization-logo">`,
		"Logo test",
		[]EmailAttachment{{
			ContentID: "organization-logo",
			Filename: "organization-logo.png",
			ContentType: "image/png",
			Data: []byte("logo"),
			Inline: true,
		}},
	)

	if !strings.Contains(message, "Content-ID: <organization-logo>") {
		t.Fatalf("CID content ID missing")
	}
	if !strings.Contains(message, "bG9nbw==") {
		t.Fatalf("base64 logo attachment missing")
	}
	if !strings.Contains(message, "cid:organization-logo") {
		t.Fatalf("HTML CID reference missing")
	}
}
