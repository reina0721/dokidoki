// Package client owns the Secrets Manager protocol and explicit credentials.
package client

import (
	"context"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"net/http"
)

type secretReader interface {
	GetSecretValue(context.Context, *secretsmanager.GetSecretValueInput, ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
}

type Client struct{ reader secretReader }

func New(region, keyID, keySecret string, transport *http.Client) Client {
	if region == "" || keyID == "" || keySecret == "" {
		return Client{}
	}
	return Client{reader: secretsmanager.NewFromConfig(aws.Config{
		Region: region, Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(keyID, keySecret, "")), HTTPClient: transport,
	})}
}
func (c Client) Configured() bool { return c.reader != nil }

// GetString distinguishes an absent SecretString from an upstream failure.
func (c Client) GetString(ctx context.Context, name string) (string, bool, error) {
	out, err := c.reader.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(name)})
	if err != nil || out == nil || out.SecretString == nil {
		return "", false, err
	}
	return *out.SecretString, true, nil
}
