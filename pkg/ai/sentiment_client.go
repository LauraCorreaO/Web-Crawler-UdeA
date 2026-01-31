package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// SentimentClient implementa el cliente para el servicio Python de análisis de sentimiento
type SentimentClient struct {
	baseURL    string
	httpClient *http.Client
	timeout    time.Duration
}

// AnalyzeSentimentRequest representa la petición al servicio Python
type AnalyzeSentimentRequest struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// AnalyzeSentimentResponse representa la respuesta del servicio Python
type AnalyzeSentimentResponse struct {
	OverallSentiment string  `json:"overall_sentiment"`
	SentimentScore   float64 `json:"sentiment_score"`
	Confidence       float64 `json:"confidence"`
}

// NewSentimentClient crea una nueva instancia del cliente de sentimiento
func NewSentimentClient(baseURL string, timeout time.Duration) *SentimentClient {
	if baseURL == "" {
		baseURL = "http://localhost:8000"
	}
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &SentimentClient{
		baseURL:    baseURL,
		httpClient: &http.Client{
			// No establecer timeout aquí para permitir que el contexto controle el timeout
		},
		timeout: timeout,
	}
}

// AnalyzeSentiment analiza el sentimiento usando el servicio Python
func (c *SentimentClient) AnalyzeSentiment(ctx context.Context, title, text string) (*AnalyzeSentimentResponse, error) {
	reqBody := AnalyzeSentimentRequest{
		Title: title,
		Text:  text,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("error serializando petición: %w", err)
	}

	url := fmt.Sprintf("%s/analyze/sentiment", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("error creando petición: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error en petición HTTP: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("error del servicio (status %d): %s", resp.StatusCode, string(body))
	}

	var response AnalyzeSentimentResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("error decodificando respuesta: %w", err)
	}

	return &response, nil
}

// Health verifica que el servicio esté disponible
func (c *SentimentClient) Health(ctx context.Context) error {
	url := fmt.Sprintf("%s/health", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("servicio no saludable (status %d)", resp.StatusCode)
	}

	return nil
}
