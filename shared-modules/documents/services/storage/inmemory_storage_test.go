package storage

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockMinIOStorage(t *testing.T) {
	s := NewMockMinIOStorage()
	ctx := context.Background()

	_, err := s.Store(ctx, StoreRequest{
		Bucket: "tenant-0001",
		Key:    "invoice/one.pdf",
		Data:   []byte("one"),
	})
	require.NoError(t, err)
	_, err = s.Store(ctx, StoreRequest{
		Bucket: "tenant-0001",
		Key:    "receipt/two.pdf",
		Data:   []byte("two"),
	})
	require.NoError(t, err)

	data, err := s.Retrieve(ctx, "tenant-0001", "invoice/one.pdf")
	require.NoError(t, err)
	assert.Equal(t, []byte("one"), data)

	exists, err := s.Exists(ctx, "tenant-0001", "invoice/one.pdf")
	require.NoError(t, err)
	assert.True(t, exists)

	items, err := s.List(ctx, "tenant-0001", "invoice/")
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "invoice/one.pdf", items[0].Key)
}
