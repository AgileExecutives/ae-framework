package services

import (
	"context"
	"testing"

	"github.com/AgileExecutives/ae-framework/shared-modules/documents/entities"
	repo "github.com/AgileExecutives/ae-framework/shared-modules/documents/repo"
	"github.com/AgileExecutives/ae-framework/shared-modules/documents/services/storage"
	"github.com/stretchr/testify/assert"
)

func TestStoreDocument_WithInMemoryRepo(t *testing.T) {
	r := repo.NewInMemoryDocumentRepo()
	minio := storage.NewInMemoryStorage()
	svc := NewDocumentServiceWithRepo(r, minio)

	req := entities.StoreDocumentRequest{
		DocumentType: "invoice",
		FileName:     "test.pdf",
		Bucket:       "docs",
		Path:         "test.pdf",
		Content:      []byte("hello"),
	}

	doc, err := svc.StoreDocument(context.Background(), 1, 2, req)
	assert.NoError(t, err)
	assert.Equal(t, "test.pdf", doc.FileName)
	assert.Equal(t, "tenant-0001", doc.StorageBucket)
	assert.Equal(t, "test.pdf", doc.StorageKey)

	content, err := svc.GetDocumentContent(context.Background(), doc.ID, 1)
	assert.NoError(t, err)
	assert.Equal(t, []byte("hello"), content)
}

func TestStoreDocument_RepeatedStorageKeyUpdatesExistingRecord(t *testing.T) {
	r := repo.NewInMemoryDocumentRepo()
	minio := storage.NewInMemoryStorage()
	svc := NewDocumentServiceWithRepo(r, minio)

	req := entities.StoreDocumentRequest{
		DocumentType:  "template",
		ReferenceType: "template",
		FileName:      "welcome.html",
		Path:          "templates/welcome.html",
		Content:       []byte("old"),
		ContentType:   "text/html",
	}
	first, err := svc.StoreDocument(context.Background(), 1, 1, req)
	assert.NoError(t, err)

	req.Content = []byte("new")
	second, err := svc.StoreDocument(context.Background(), 1, 1, req)
	assert.NoError(t, err)
	assert.Equal(t, first.ID, second.ID)

	docs, total, err := r.List(context.Background(), 1, entities.ListDocumentsRequest{})
	assert.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, docs, 1)

	content, err := svc.GetDocumentContent(context.Background(), second.ID, 1)
	assert.NoError(t, err)
	assert.Equal(t, []byte("new"), content)
}

func TestStoreDocument_SameTemplatePathIsTenantScoped(t *testing.T) {
	r := repo.NewInMemoryDocumentRepo()
	minio := storage.NewInMemoryStorage()
	svc := NewDocumentServiceWithRepo(r, minio)

	req := entities.StoreDocumentRequest{
		DocumentType:  "template",
		ReferenceType: "template",
		FileName:      "welcome.html",
		Path:          "templates/welcome.html",
		Content:       []byte("tenant content"),
		ContentType:   "text/html",
	}

	first, err := svc.StoreDocument(context.Background(), 1, 1, req)
	assert.NoError(t, err)
	second, err := svc.StoreDocument(context.Background(), 2, 1, req)
	assert.NoError(t, err)

	assert.Equal(t, "tenants/1/templates/welcome.html", first.StorageKey)
	assert.Equal(t, "tenants/2/templates/welcome.html", second.StorageKey)
	assert.NotEqual(t, first.ID, second.ID)
}
