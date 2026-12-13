package testutil

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/config"
)

// Test S3 credentials (a throwaway container, never a real account).
const (
	s3AccessKey = "test-access"
	s3SecretKey = "test-secret"
)

// seaweed is the one SeaweedFS container shared by a test binary.
var seaweed struct {
	once     sync.Once
	endpoint *url.URL
	err      error
}

// NewS3 returns storage settings for a fresh, empty bucket. The first call
// in a test binary starts SeaweedFS (the image pinned in deploy/compose)
// with the same S3 identity setup as compose.
func NewS3(t testing.TB) config.S3 {
	t.Helper()
	seaweed.once.Do(func() { seaweed.endpoint, seaweed.err = startSeaweed(context.Background()) })
	if seaweed.err != nil {
		t.Fatalf("test s3: %v", seaweed.err)
	}
	cfg := config.S3{
		Endpoint: seaweed.endpoint, Region: "us-east-1", Bucket: "t-" + strings.ToLower(rand.Text()),
		AccessKey: s3AccessKey, SecretKey: s3SecretKey,
	}
	client := s3.New(s3.Options{
		Region: cfg.Region, BaseEndpoint: aws.String(cfg.Endpoint.String()), UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(s3AccessKey, s3SecretKey, ""),
	})
	if _, err := client.CreateBucket(t.Context(), &s3.CreateBucketInput{Bucket: &cfg.Bucket}); err != nil {
		t.Fatalf("create bucket: %v", err)
	}
	warmUp(t, client, cfg.Bucket)
	return cfg
}

// warmUp writes and deletes one object. SeaweedFS allocates a new bucket's
// storage on its first write and answers 500 to writes that race that
// allocation, so tests start only once the bucket takes writes.
func warmUp(t testing.TB, client *s3.Client, bucket string) {
	t.Helper()
	key := ".warm-up"
	var err error
	for range 40 {
		if _, err = client.PutObject(t.Context(), &s3.PutObjectInput{Bucket: &bucket, Key: &key, Body: strings.NewReader("x")}); err == nil {
			_, err = client.DeleteObject(t.Context(), &s3.DeleteObjectInput{Bucket: &bucket, Key: &key})
			if err != nil {
				t.Fatalf("warm up bucket: %v", err)
			}
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("bucket %s never took a write: %v", bucket, err)
}

func startSeaweed(ctx context.Context) (*url.URL, error) {
	img, err := composeImage("seaweedfs")
	if err != nil {
		return nil, err
	}
	identity := fmt.Sprintf(`{"identities":[{"name":"test","credentials":[{"accessKey":%q,"secretKey":%q}],"actions":["Admin","Read","Write","List","Tagging"]}]}`, s3AccessKey, s3SecretKey)
	c, err := testcontainers.Run(ctx, img,
		testcontainers.WithEntrypoint("/bin/sh", "-c"),
		testcontainers.WithCmd(fmt.Sprintf("printf '%%s' '%s' > /tmp/s3.json && exec weed server -dir=/data -ip.bind=0.0.0.0 -volume.max=1000 -master.volumeSizeLimitMB=16 -s3 -s3.config=/tmp/s3.json", identity)),
		// Each bucket gets its own volumes; grow one at a time, not seven.
		testcontainers.WithEnv(map[string]string{"WEED_MASTER_VOLUME_GROWTH_COPY_1": "1"}),
		testcontainers.WithExposedPorts("8333/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/healthz").WithPort("8333/tcp")),
	)
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", img, err)
	}
	endpoint, err := c.PortEndpoint(ctx, "8333/tcp", "http")
	if err != nil {
		return nil, err
	}
	return url.Parse(endpoint)
}

// PutObject stores body at key through a presigned upload, as a runner would.
func PutObject(t testing.TB, s *blob.Store, key, body string) {
	t.Helper()
	url, h, err := s.PresignPut(t.Context(), key, "text/plain", int64(len(body)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if code := PutPresigned(t, url, h, body); code != http.StatusOK {
		t.Fatalf("put %s: %d", key, code)
	}
}
