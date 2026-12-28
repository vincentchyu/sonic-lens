package objectstorage

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go/metrics/smithyotelmetrics"
	"github.com/aws/smithy-go/tracing/smithyoteltracing"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	s3DialTimeout           = 3 * time.Second
	s3TLSHandshakeTimeout   = 3 * time.Second
	s3ResponseHeaderTimeout = 8 * time.Second
	s3RequestTimeout        = 15 * time.Second
	s3EnsureBucketTimeout   = 10 * time.Second
)

// S3Provider 使用 S3 兼容接口（MinIO/R2/AWS）实现对象存储能力。
type S3Provider struct {
	client  *s3.Client
	cfg     config.ObjectStorageConfig
	buckets map[string]struct{}
}

func newS3HTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   s3DialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   s3TLSHandshakeTimeout,
		ResponseHeaderTimeout: s3ResponseHeaderTimeout,
		IdleConnTimeout:       60 * time.Second,
	}
	return &http.Client{
		Timeout:   s3RequestTimeout,
		Transport: transport,
	}
}

// NewS3Provider 创建 S3 兼容 Provider。
func NewS3Provider(cfg config.ObjectStorageConfig) (*S3Provider, error) {
	endpoint := normalizeEndpoint(cfg.Endpoint, cfg.UseSSL)
	region := cmp.Or(strings.TrimSpace(cfg.Region), "auto")

	awsCfg := aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
	}
	if endpoint != "" {
		awsCfg.BaseEndpoint = aws.String(endpoint)
	}

	httpClient := newS3HTTPClient()
	client := s3.NewFromConfig(
		awsCfg, func(o *s3.Options) {
			o.HTTPClient = httpClient
			o.UsePathStyle = cfg.ForcePathStyle || endpoint != ""
			o.TracerProvider = smithyoteltracing.Adapt(telemetry.GetTracerProvider())
			o.MeterProvider = smithyotelmetrics.Adapt(telemetry.GetMeterProvider())
		},
	)

	bucketList := cfg.NormalizedBuckets()
	if len(bucketList) == 0 {
		return nil, fmt.Errorf("object storage buckets is empty")
	}
	allowedBuckets := make(map[string]struct{}, len(bucketList))
	for _, b := range bucketList {
		allowedBuckets[b] = struct{}{}
	}

	provider := &S3Provider{
		client:  client,
		cfg:     cfg,
		buckets: allowedBuckets,
	}
	ensureCtx, cancel := context.WithTimeout(context.Background(), s3EnsureBucketTimeout)
	defer cancel()
	for _, bucket := range bucketList {
		if err := provider.ensureBucket(ensureCtx, bucket); err != nil {
			return nil, err
		}
	}
	return provider, nil
}

// parseBucketAndKey 按 <bucket>/<object_path> 规范解析物理 bucket 与对象键，
// 并校验 bucket 是否在已声明的配置白名单内。
func (s *S3Provider) parseBucketAndKey(objectKey string) (string, string, error) {
	normalized := JoinObjectKey(objectKey)
	bucket, key, ok := strings.Cut(normalized, "/")
	if !ok || bucket == "" || key == "" {
		return "", "", fmt.Errorf("invalid object key %q: expected <bucket>/<key>", objectKey)
	}
	allowed := s.buckets
	if len(allowed) == 0 {
		if bucketList := s.cfg.NormalizedBuckets(); len(bucketList) > 0 {
			allowed = make(map[string]struct{}, len(bucketList))
			for _, b := range bucketList {
				allowed[b] = struct{}{}
			}
		}
	}
	if len(allowed) > 0 {
		if _, exists := allowed[bucket]; !exists {
			return "", "", fmt.Errorf("object storage bucket %q is not configured", bucket)
		}
	}
	return bucket, key, nil
}

func (s *S3Provider) ensureBucket(ctx context.Context, bucket string) error {
	bucket = strings.TrimSpace(bucket)
	if bucket == "" {
		return fmt.Errorf("object storage bucket is empty")
	}
	_, err := s.client.HeadBucket(
		ctx, &s3.HeadBucketInput{
			Bucket: aws.String(bucket),
		},
	)
	if err == nil {
		return nil
	}

	_, createErr := s.client.CreateBucket(
		ctx, &s3.CreateBucketInput{
			Bucket: aws.String(bucket),
		},
	)
	if createErr != nil {
		return fmt.Errorf("head/create bucket %s failed: %w", bucket, errors.Join(err, createErr))
	}
	return nil
}

func (s *S3Provider) CheckObjectExists(ctx context.Context, objectKey string) (bool, string, error) {
	bucket, key, err := s.parseBucketAndKey(objectKey)
	if err != nil {
		return false, "", err
	}
	out, err := s.client.HeadObject(
		ctx, &s3.HeadObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		},
	)
	if err != nil {
		var notFound *types.NotFound
		if strings.Contains(strings.ToLower(err.Error()), "not found") || strings.Contains(
			strings.ToLower(err.Error()), "no such key",
		) || strings.Contains(strings.ToLower(err.Error()), "status code: 404") || errors.As(err, &notFound) {
			return false, "", nil
		}
		return false, "", err
	}

	return true, strings.TrimSpace(aws.ToString(out.ContentType)), nil
}

func (s *S3Provider) UploadFileToObject(ctx context.Context, objectKey, filePath, contentType string) error {
	payload, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	return s.UploadBytesToObject(ctx, objectKey, payload, contentType)
}

func (s *S3Provider) UploadBytesToObject(ctx context.Context, objectKey string, payload []byte, contentType string) error {
	if len(payload) == 0 {
		return nil
	}
	bucket, key, err := s.parseBucketAndKey(objectKey)
	if err != nil {
		return err
	}
	input := &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(payload),
	}
	if strings.TrimSpace(contentType) != "" {
		input.ContentType = aws.String(strings.TrimSpace(contentType))
	}
	_, err = s.client.PutObject(ctx, input)
	return err
}

func (s *S3Provider) DeleteObject(ctx context.Context, objectKey string) error {
	bucket, key, err := s.parseBucketAndKey(objectKey)
	if err != nil {
		return err
	}
	_, err = s.client.DeleteObject(
		ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		},
	)
	return err
}

func (s *S3Provider) DeleteObjects(ctx context.Context, objectKeys []string) error {
	if len(objectKeys) == 0 {
		return nil
	}
	grouped := make(map[string][]types.ObjectIdentifier)
	for _, rawKey := range objectKeys {
		if strings.TrimSpace(rawKey) == "" {
			continue
		}
		bucket, key, err := s.parseBucketAndKey(rawKey)
		if err != nil {
			return err
		}
		grouped[bucket] = append(grouped[bucket], types.ObjectIdentifier{Key: aws.String(key)})
	}
	for bucket, objects := range grouped {
		if len(objects) == 0 {
			continue
		}
		_, err := s.client.DeleteObjects(
			ctx, &s3.DeleteObjectsInput{
				Bucket: aws.String(bucket),
				Delete: &types.Delete{
					Objects: objects,
					Quiet:   aws.Bool(true),
				},
			},
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *S3Provider) GetObjectCDNURL(objectKey string) string {
	return BuildObjectCDNURL(s.cfg, objectKey)
}

// BuildObjectCDNURL 将 <bucket>/<object_path> 逻辑键转换为带 bucket 隔离的相对访问路径。
// - 未配置 CDNURL 或仅配置纯域名时，返回 /<bucket>/<escapedKey>；
// - 若 CDNURL 自带路径前缀且与 bucket 同名（兼容历史单 bucket 配置如 /album），不重复拼接 bucket；
// - 其余带路径前缀的 CDNURL（如 /media）返回 /media/<bucket>/<escapedKey>，避免多 bucket 路径撞车。
func BuildObjectCDNURL(cfg config.ObjectStorageConfig, objectKey string) string {
	normalized := JoinObjectKey(objectKey)
	bucket, key, ok := strings.Cut(normalized, "/")
	if !ok || bucket == "" || key == "" {
		return ""
	}
	escaped := escapeObjectKey(key)
	cdn := strings.TrimSpace(cfg.CDNURL)
	if cdn != "" {
		base := ""
		if strings.HasPrefix(cdn, "/") {
			base = strings.TrimRight(cdn, "/")
		} else if parsed, err := url.Parse(cdn); err == nil {
			base = strings.TrimRight(parsed.Path, "/")
		}
		if base != "" && base != "/"+bucket {
			return base + "/" + bucket + "/" + escaped
		}
	}
	return "/" + bucket + "/" + escaped
}

func (s *S3Provider) BuildOriginalObjectKey(bucket, seed string) string {
	cleanedBucket := strings.Trim(strings.TrimSpace(bucket), "/")
	if cleanedBucket == "" {
		return ""
	}
	sum := sha1.Sum([]byte(strings.TrimSpace(seed)))
	hash := hex.EncodeToString(sum[:])
	return JoinObjectKey(cleanedBucket, s.cfg.BasePrefix, s.cfg.OriginalPrefix, hash)
}

// ResolvePublicBaseURL 从对象存储配置解析可直接用于浏览器的公开 origin（scheme://host[:port]）。
// 优先使用 CDNURL 的 origin，其次回退到 Endpoint。
func ResolvePublicBaseURL(cfg config.ObjectStorageConfig) string {
	for _, candidate := range []string{
		strings.TrimSpace(cfg.CDNURL),
		normalizeEndpoint(cfg.Endpoint, cfg.UseSSL),
	} {
		if candidate == "" || strings.HasPrefix(candidate, "/") {
			continue
		}
		if parsed, err := url.Parse(candidate); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			return parsed.Scheme + "://" + parsed.Host
		}
	}
	return ""
}

// BuildPublicURL 将对象存储相对路径拼接为可直接渲染的绝对 URL。
// - 空值、data:、blob:、/static/ 主服务静态资源与非回环绝对 URL 原样返回；
// - 历史固化的回环绝对 URL（127.0.0.1 / localhost / ::1）仅在当前配置了非回环公开 origin 时替换 origin，
//   避免本机开发场景下丢失对象存储端口（如 :9000）；
// - 相对路径在公开 origin 可用时拼接为绝对 URL，否则保持相对路径。
func BuildPublicURL(raw string) string {
	return BuildPublicURLWithBase(raw, ResolvePublicBaseURL(config.ConfigObj.ObjectStorage))
}

// BuildPublicURLWithBase 无全局状态版本，便于单元测试与显式传入公开 origin。
func BuildPublicURLWithBase(raw, base string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, "data:") || strings.HasPrefix(trimmed, "blob:") || strings.HasPrefix(trimmed, "/static/") {
		return trimmed
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		if base == "" {
			return trimmed
		}
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Host == "" || !isLoopbackHost(parsed.Hostname()) {
			return trimmed
		}
		baseParsed, err := url.Parse(base)
		if err != nil || baseParsed.Host == "" || isLoopbackHost(baseParsed.Hostname()) {
			return trimmed
		}
		return base + parsed.RequestURI()
	}
	if base == "" {
		return trimmed
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	return base + trimmed
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]")) {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

func normalizeEndpoint(endpoint string, useSSL bool) string {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return strings.TrimRight(trimmed, "/")
	}
	scheme := "http"
	if useSSL {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, strings.TrimRight(trimmed, "/"))
}

func escapeObjectKey(key string) string {
	parts := strings.Split(key, "/")
	escaped := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		escaped = append(escaped, url.PathEscape(part))
	}
	return strings.Join(escaped, "/")
}
