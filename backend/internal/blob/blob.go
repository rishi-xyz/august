// Package blob keeps artifacts in S3-compatible object storage and signs
// short-lived URLs for them. Only the API holds bucket credentials: browsers
// and runners get presigned URLs (threat T9, system-overview.md).
package blob

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/august-dev/august/backend/internal/config"
)

// ErrNotFound means no object exists at the key.
var ErrNotFound = errors.New("blob: object not found")

// Store is one bucket.
type Store struct {
	api     *s3.Client
	presign *s3.PresignClient
	bucket  string
}

// New returns a Store for cfg.
func New(cfg config.S3) *Store {
	opts := func(endpoint string) s3.Options {
		o := s3.Options{Region: cfg.Region, UsePathStyle: endpoint != ""}
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		if cfg.AccessKey != "" {
			o.Credentials = credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")
		}
		return o
	}
	endpoint, public := "", ""
	if cfg.Endpoint != nil {
		endpoint, public = cfg.Endpoint.String(), cfg.Endpoint.String()
	}
	if cfg.PublicEndpoint != nil {
		public = cfg.PublicEndpoint.String()
	}
	return &Store{
		api:     s3.New(opts(endpoint)),
		presign: s3.NewPresignClient(s3.New(opts(public))),
		bucket:  cfg.Bucket,
	}
}

// PresignPut returns a URL that accepts exactly one PUT of size bytes of
// contentType at key until ttl passes, and the headers the request must
// carry. Both headers are signed, so other sizes or types are refused.
func (s *Store) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, http.Header, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, ContentType: &contentType, ContentLength: &size,
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", nil, fmt.Errorf("blob: presign put %s: %w", key, err)
	}
	h := http.Header{}
	for k, v := range req.SignedHeader {
		if k != "Host" {
			h[k] = v
		}
	}
	return req.URL, h, nil
}

// PresignGet returns a URL that downloads key until ttl passes. The response
// is served with contentType and contentDisposition whatever the object's
// stored metadata says.
func (s *Store) PresignGet(ctx context.Context, key, contentType, contentDisposition string, ttl time.Duration) (string, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: &s.bucket, Key: &key, ResponseContentType: &contentType, ResponseContentDisposition: &contentDisposition,
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("blob: presign get %s: %w", key, err)
	}
	return req.URL, nil
}

// Object is what Head reports about a stored object.
type Object struct {
	Size        int64
	ContentType string
}

// Head reads an object's size and type.
func (s *Store) Head(ctx context.Context, key string) (Object, error) {
	out, err := s.api.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		if apiErr, ok := errors.AsType[smithy.APIError](err); ok && (apiErr.ErrorCode() == "NotFound" || apiErr.ErrorCode() == "NoSuchKey") {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("blob: head %s: %w", key, err)
	}
	return Object{Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

// deleteBatch is S3's limit on keys per DeleteObjects call.
const deleteBatch = 1000

// Delete removes the objects at keys. Keys with no object are not an error,
// so a retried delete succeeds.
func (s *Store) Delete(ctx context.Context, keys []string) error {
	for batch := range slices.Chunk(keys, deleteBatch) {
		ids := make([]types.ObjectIdentifier, len(batch))
		for i := range batch {
			ids[i] = types.ObjectIdentifier{Key: &batch[i]}
		}
		out, err := s.api.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: &s.bucket, Delete: &types.Delete{Objects: ids, Quiet: aws.Bool(true)},
		})
		if err != nil {
			return fmt.Errorf("blob: delete %d objects: %w", len(batch), err)
		}
		if len(out.Errors) > 0 {
			e := out.Errors[0]
			return fmt.Errorf("blob: delete %s: %s (%d of %d keys failed)", aws.ToString(e.Key), aws.ToString(e.Code), len(out.Errors), len(batch))
		}
	}
	return nil
}

// Ping checks that the bucket is reachable with the configured credentials.
func (s *Store) Ping(ctx context.Context) error {
	if _, err := s.api.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.bucket}); err != nil {
		return fmt.Errorf("blob: bucket %s: %w", s.bucket, err)
	}
	return nil
}
