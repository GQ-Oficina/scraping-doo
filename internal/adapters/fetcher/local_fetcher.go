package fetcher

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// LocalFixtureFetcher serves saved local HTML snapshots for offline demos and tests.
type LocalFixtureFetcher struct {
	listFile string
	itemFile string
}

// NewLocalFixtureFetcher constructs a fetcher backed by local list and detail HTML files.
func NewLocalFixtureFetcher(listFile, itemFile string) *LocalFixtureFetcher {
	return &LocalFixtureFetcher{
		listFile: listFile,
		itemFile: itemFile,
	}
}

// Fetch returns the local detail snapshot for /property/ URLs or the list snapshot otherwise.
func (f *LocalFixtureFetcher) Fetch(_ context.Context, targetURL string) (io.ReadCloser, error) {
	path := f.listFile
	if strings.Contains(targetURL, "/property/") {
		path = f.itemFile
	}
	if path == "" {
		return nil, fmt.Errorf("no local fixture configured for %s", targetURL)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open fixture %s: %w", path, err)
	}
	return file, nil
}
