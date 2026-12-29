package taskflow

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"chaos-go/internal/framework/httpclient"
)

const rawFetchTimeout = 15 * time.Second

func fetchRawContent(ctx context.Context, rawURL string) (string, error) {
	client := httpclient.New(rawFetchTimeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("状态码 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}