package services

import (
	"mime"
	"strings"
	"testing"
)

func TestComposeMessageEncodesUTF8Subject(t *testing.T) {
	service := &EmailService{}

	for _, message := range []string{
		service.composeMessage("client@example.com", "Anmeldung fast geschafft äüö", "<p>Test</p>", "Test"),
		service.composeMessageWithAttachments("client@example.com", "Anmeldung fast geschafft äüö", "<p>Test</p>", "Test", nil),
	} {
		encoded := mime.BEncoding.Encode("UTF-8", "Anmeldung fast geschafft äüö")
		if !strings.Contains(message, "Subject: "+encoded+"\r\n") {
			t.Fatalf("UTF-8 subject is not RFC 2047 encoded: %q", message)
		}
		if strings.Contains(message, "Subject: Anmeldung fast geschafft äüö\r\n") {
			t.Fatalf("UTF-8 subject was written as a raw header")
		}
	}
}

func TestComposeMessageWithLogoAttachment(t *testing.T) {
	service := &EmailService{}
	message := service.composeMessageWithAttachments(
		"client@example.com",
		"Logo test",
		`<img src="cid:organization-logo">`,
		"Logo test",
		[]EmailAttachment{{
			ContentID:   "organization-logo",
			Filename:    "organization-logo.png",
			ContentType: "image/png",
			Data:        []byte("logo"),
			Inline:      true,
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
