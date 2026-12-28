package storage

import (
	"github.com/crumbleerp/flow/schema"
	"net/url"
	"strings"
	"testing"
)

func TestUploadSignature(t *testing.T) {
	s := New(schema.S3{Region: "us-east-1", Bucket: "flow"}, Credentials{Access: "test", Secret: "test"})
	raw, err := s.Upload(t.Context(), "example", "image/png", 128)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	headers := u.Query().Get("X-Amz-SignedHeaders")
	if !strings.Contains(headers, "content-length") || !strings.Contains(headers, "content-type") || u.Path != "/attachments/pending/example" {
		t.Fatal(headers, u.Path)
	}
}
