package blob

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const (
	UploadTTL   = 5 * time.Minute
	DownloadTTL = 10 * time.Minute
)

type Store struct {
	Bucket  string
	client  *s3.Client
	presign *s3.PresignClient
}

func New(ctx context.Context, bucket string) (*Store, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	client := s3.NewFromConfig(cfg)
	return &Store{Bucket: bucket, client: client, presign: s3.NewPresignClient(client)}, nil
}

func (s *Store) UploadURL(ctx context.Context, key, contentType string, size int64) (string, time.Time, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.Bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}, s3.WithPresignExpires(UploadTTL))
	if err != nil {
		return "", time.Time{}, err
	}
	return req.URL, time.Now().Add(UploadTTL).UTC(), nil
}

func (s *Store) DownloadURL(ctx context.Context, key string) (string, time.Time, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(DownloadTTL))
	if err != nil {
		return "", time.Time{}, err
	}
	return req.URL, time.Now().Add(DownloadTTL).UTC(), nil
}

var ErrNotFound = errors.New("object not found")

func (s *Store) Size(ctx context.Context, key string) (int64, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(key),
	})
	var nf *types.NotFound
	if errors.As(err, &nf) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return aws.ToInt64(out.ContentLength), nil
}
