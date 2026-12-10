package documents

import (
	"testing"

	"github.com/AgileExecutives/ae-framework/shared-modules/documents/services/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockMinIOMode(t *testing.T) {
	t.Setenv("MOCK_MINIO", "true")
	t.Setenv("MOCK_DOCUMENT_STORAGE", "")
	t.Setenv("MOCK_DOCUMENTS_BACKEND", "")
	t.Setenv("DOCUMENT_STORAGE_BACKEND", "")

	module := NewCoreModule()
	require.NoError(t, module.ensureMinIOStorage())

	_, ok := module.minioStorage.(*storage.InMemoryStorage)
	assert.True(t, ok)
}
