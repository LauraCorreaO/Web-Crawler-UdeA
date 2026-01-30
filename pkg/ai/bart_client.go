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

// BARTClient implementa el cliente para el servicio Python de clasificación y extracción
// Implementa la interfaz Client para extracción de investigación
type BARTClient struct {
	baseURL    string
	httpClient *http.Client
	timeout    time.Duration
}

// ClassifyThemeRequest representa la petición al servicio Python para clasificación de temas
type ClassifyThemeRequest struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// ClassifyThemeResponse representa la respuesta del servicio Python para clasificación
type ClassifyThemeResponse struct {
	Theme      string  `json:"theme"`
	Confidence float64 `json:"confidence,omitempty"`
}

// NewBARTClient crea una nueva instancia del cliente BART
func NewBARTClient(baseURL string, timeout time.Duration) *BARTClient {
	if baseURL == "" {
		baseURL = "http://localhost:8000"
	}
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &BARTClient{
		baseURL:    baseURL,
		httpClient: &http.Client{
			// No establecer timeout aquí para permitir que el contexto controle el timeout
			// Esto permite que los reintentos con timeouts incrementales funcionen correctamente
		},
		timeout: timeout, // Mantener para compatibilidad con otros métodos
	}
}

// ClassifyTheme clasifica el tema del artículo usando el servicio Python
func (c *BARTClient) ClassifyTheme(ctx context.Context, title, text string) (string, error) {
	reqBody := ClassifyThemeRequest{
		Title: title,
		Text:  text,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("error serializando petición: %w", err)
	}

	url := fmt.Sprintf("%s/classify/theme", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("error creando petición: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("error en petición HTTP: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("error del servicio (status %d): %s", resp.StatusCode, string(body))
	}

	var response ClassifyThemeResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return "", fmt.Errorf("error decodificando respuesta: %w", err)
	}

	return response.Theme, nil
}

// Health verifica que el servicio esté disponible
func (c *BARTClient) Health(ctx context.Context) error {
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
