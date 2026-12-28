// Package storage handles private object transfers for Flow.
package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/crumbleerp/flow/schema"
)

var ErrUnavailable = errors.New("attachment storage unavailable")
var ErrInvalid = errors.New("attachment does not match the upload")

type Credentials struct{ Access, Secret, Token string }
type Store struct {
	client         *s3.Client
	signer         *s3.PresignClient
	bucket, prefix string
}

func New(cfg schema.S3, auth Credentials) *Store {
	options := s3.Options{Region: cfg.Region, Credentials: credentials.NewStaticCredentialsProvider(auth.Access, auth.Secret, auth.Token), RetryMaxAttempts: 2, RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired, HTTPClient: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
	if cfg.Endpoint != "" {
		options.BaseEndpoint = aws.String(cfg.Endpoint)
		options.UsePathStyle = true
	}
	if cfg.Prefix == "" {
		cfg.Prefix = "attachments/"
	}
	c := s3.New(options)
	return &Store{c, s3.NewPresignClient(c), cfg.Bucket, cfg.Prefix}
}

func (s *Store) Upload(ctx context.Context, id, media string, size int) (string, error) {
	p, err := s.signer.PresignPutObject(ctx, &s3.PutObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + "pending/" + id), ContentType: &media, ContentLength: aws.Int64(int64(size))}, s3.WithPresignExpires(10*time.Minute))
	if err != nil {
		return "", ErrUnavailable
	}
	return p.URL, nil
}

func (s *Store) Download(ctx context.Context, id string) (string, error) {
	p, err := s.signer.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + "ready/" + id), ResponseContentDisposition: aws.String("attachment")}, s3.WithPresignExpires(5*time.Minute))
	if err != nil {
		return "", ErrUnavailable
	}
	return p.URL, nil
}

// Only the staging key can be written by a client. Copy exactly the version
// inspected below, replacing client metadata even on a matching ETag.
func (s *Store) Confirm(ctx context.Context, id, media string, size int) error {
	key := s.prefix + "pending/" + id
	obj, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		var missing *types.NoSuchKey
		if errors.As(err, &missing) {
			return ErrInvalid
		}
		return ErrUnavailable
	}
	defer obj.Body.Close()
	if aws.ToInt64(obj.ContentLength) != int64(size) || aws.ToString(obj.ContentType) != media || obj.ETag == nil {
		return ErrInvalid
	}
	head, err := io.ReadAll(io.LimitReader(obj.Body, 512))
	if err != nil {
		return ErrUnavailable
	}
	detected, _, _ := strings.Cut(http.DetectContentType(head), ";")
	if media != "application/octet-stream" && media != detected {
		return ErrInvalid
	}
	_, err = s.client.CopyObject(ctx, &s3.CopyObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + "ready/" + id), CopySource: aws.String(s.bucket + "/" + key), CopySourceIfMatch: obj.ETag, MetadataDirective: types.MetadataDirectiveReplace, ContentType: &media, ContentDisposition: aws.String("attachment")})
	if err != nil {
		return ErrUnavailable
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, id string, ready bool) error {
	path := "pending/"
	if ready {
		path = "ready/"
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: aws.String(s.prefix + path + id)})
	if err != nil {
		return ErrUnavailable
	}
	return nil
}
