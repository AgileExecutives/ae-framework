package services

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPDFServiceConvertHTMLToPDF(t *testing.T) {
	svc := NewPDFService(nil, nil)
	pdf, err := svc.convertHTMLToPDF(context.Background(), `<!doctype html><html><body><h1>Test Invoice</h1></body></html>`)
	require.NoError(t, err)
	require.NotEmpty(t, pdf)
	assert.True(t, bytes.HasPrefix(pdf, []byte("%PDF-")), "generated document should use PDF format")
}
