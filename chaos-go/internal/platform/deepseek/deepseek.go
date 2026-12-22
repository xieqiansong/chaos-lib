package deepseek

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/httpclient"
)

const (
	defaultBaseURL = "https://api.deepseek.com"
	defaultModel   = "deepseek-chat"
	chatPath       = "/chat/completions"

	requestTimeout = 60 * time.Second
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	Temperature    float64       `json:"temperature"`
	ResponseFormat struct {
		Type string `json:"type"`
	} `json:"response_format"`
}

type Usage struct {
	PromptTokens          int `json:"prompt_tokens"`
	CompletionTokens      int `json:"completion_tokens"`
	TotalTokens           int `json:"total_tokens"`
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func Chat(system, user string) (string, *Usage, error) {
	apiKey := config.GetConfig().DeepSeek.APIKey
	if apiKey == "" {
		return "", nil, fmt.Errorf("未配置 DeepSeek API Key，请在服务端 configs/config.yaml 中设置后使用 AI 评分")
	}

	reqBody := chatRequest{
		Model:       defaultModel,
		Temperature: 0.2,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
	}
	reqBody.ResponseFormat.Type = "json_object"

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", nil, err
	}

	url := defaultBaseURL + chatPath
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := httpclient.New(requestTimeout)
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("请求 DeepSeek 失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, fmt.Errorf("读取 DeepSeek 响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		slog.Warn("DeepSeek chat 返回错误", "status", resp.StatusCode, "body", string(body))
		return "", nil, fmt.Errorf("DeepSeek 返回错误(%d): %s", resp.StatusCode, string(body))
	}

	var cr chatResponse
	if err := json.Unmarshal(body, &cr); err != nil {
		return "", nil, fmt.Errorf("解析 DeepSeek 响应失败: %w", err)
	}
	if len(cr.Choices) == 0 {
		return "", nil, fmt.Errorf("DeepSeek 未返回内容")
	}
	return cr.Choices[0].Message.Content, &cr.Usage, nil
}
