// Package objectstore ky URL upload thang len S3 (presigned PUT).
//
// File KHONG di qua Chat: FE PUT bytes len uploadUrl, Chat chi luu URL cong khai.
// Chay voi AWS S3 lan S3-compatible (MinIO, Wasabi, R2...) qua Endpoint +
// ForcePathStyle. Ky bang aws-sdk-go-v2 (SigV4), khong goi mang khi ky.
package objectstore

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type Config struct {
	Endpoint        string // rong = AWS theo Region
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	ForcePathStyle  bool
	// PublicBaseURL: goc URL cong khai cua file (CDN). Rong = URL S3 cua bucket.
	PublicBaseURL string
}

// PresignedPut: URL ky san de PUT 1 file. Headers PHAI gui dung y nguyen
// (nam trong chu ky), sai -> S3 tra 403 SignatureDoesNotMatch.
type PresignedPut struct {
	URL       string
	Method    string
	Headers   map[string]string
	ExpiresAt time.Time
}

type Client struct {
	presign    *s3.PresignClient
	bucket     string
	publicBase string
}

func New(cfg Config) (*Client, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("objectstore: thieu bucket")
	}
	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return nil, fmt.Errorf("objectstore: thieu access key")
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	opts := s3.Options{
		Region:       region,
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		UsePathStyle: cfg.ForcePathStyle,
	}
	if cfg.Endpoint != "" {
		if _, err := url.ParseRequestURI(cfg.Endpoint); err != nil {
			return nil, fmt.Errorf("objectstore: S3_ENDPOINT khong hop le: %w", err)
		}
		opts.BaseEndpoint = aws.String(cfg.Endpoint)
	}

	publicBase := strings.TrimRight(cfg.PublicBaseURL, "/")
	if publicBase == "" {
		publicBase = defaultPublicBase(cfg.Endpoint, region, cfg.Bucket, cfg.ForcePathStyle)
	}
	if _, err := url.ParseRequestURI(publicBase); err != nil {
		return nil, fmt.Errorf("objectstore: S3_PUBLIC_BASE_URL khong hop le: %w", err)
	}

	return &Client{
		presign:    s3.NewPresignClient(s3.New(opts)),
		bucket:     cfg.Bucket,
		publicBase: publicBase,
	}, nil
}

// defaultPublicBase: URL doc file khi khong co CDN rieng.
func defaultPublicBase(endpoint, region, bucket string, pathStyle bool) string {
	if endpoint == "" {
		return fmt.Sprintf("https://%s.s3.%s.amazonaws.com", bucket, region)
	}
	if pathStyle {
		return strings.TrimRight(endpoint, "/") + "/" + bucket
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return strings.TrimRight(endpoint, "/") + "/" + bucket
	}
	u.Host = bucket + "." + u.Host
	return strings.TrimRight(u.String(), "/")
}

// PresignPut ky URL PUT cho key. Content-Type va Content-Length nam trong chu ky:
// FE khong doi duoc loai file, va khong upload qua dung luong da khai.
func (c *Client) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (*PresignedPut, error) {
	req, err := c.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return nil, fmt.Errorf("objectstore: ky URL that bai: %w", err)
	}
	headers := map[string]string{"Content-Type": contentType}
	for k, v := range req.SignedHeader {
		// Host / Content-Length trinh duyet tu dat (khong cho JS dat), khong tra cho FE.
		if strings.EqualFold(k, "host") || strings.EqualFold(k, "content-length") || len(v) == 0 {
			continue
		}
		headers[http.CanonicalHeaderKey(k)] = v[0]
	}
	method := req.Method
	if method == "" {
		method = http.MethodPut
	}
	return &PresignedPut{
		URL: req.URL, Method: method, Headers: headers,
		ExpiresAt: time.Now().Add(ttl),
	}, nil
}

// PublicURL: URL cong khai cua key (luu trong tin nhan).
func (c *Client) PublicURL(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return c.publicBase + "/" + strings.Join(parts, "/")
}

// PublicHost: host cua URL cong khai — tu dong duoc chap nhan khi gui tin.
func (c *Client) PublicHost() string {
	u, err := url.Parse(c.publicBase)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
