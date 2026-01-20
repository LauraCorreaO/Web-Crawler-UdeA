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

// ExtractResearchRequest representa la petición al servicio Python para extracción
type ExtractResearchRequest struct {
	Text string `json:"text"`
}

// ExtractResearchResponse representa la respuesta del servicio Python para extracción
type ExtractResearchResponse struct {
	StudyDescription string   `json:"study_description"`
	Findings         []string `json:"findings"`
	Project          string   `json:"project"`
	Results          []string `json:"results"`
	SocialImpact     string   `json:"social_impact"`
	ResearchSummary  string   `json:"research_summary"`
}

// ExtractEntitiesRequest representa la petición al servicio Python para extracción de entidades
type ExtractEntitiesRequest struct {
	Text string `json:"text"`
}

// ExtractEntitiesResponse representa la respuesta del servicio Python para extracción de entidades
type ExtractEntitiesResponse struct {
	Researchers    []string `json:"researchers"`
	ResearchGroups []string `json:"research_groups"`
	Faculties      []string `json:"faculties"`
	Centers        []string `json:"centers"`
	Organizations  []string `json:"organizations"`
	Populations    []string `json:"populations"`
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
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		timeout: timeout,
	}
}

// ClassifyTheme clasifica el tema de un artículo usando el servicio Python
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

// ExtractResearchInfo extrae información de investigación de un texto usando el servicio Python
// Implementa la interfaz Client
func (c *BARTClient) ExtractResearchInfo(text string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	reqBody := ExtractResearchRequest{
		Text: text,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("error serializando petición: %w", err)
	}

	url := fmt.Sprintf("%s/extract/research", c.baseURL)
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

	var response ExtractResearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("error decodificando respuesta: %w", err)
	}

	// Convertir a formato map[string]string esperado por la interfaz
	result := make(map[string]string)
	result["study_description"] = response.StudyDescription
	result["project"] = response.Project
	result["social_impact"] = response.SocialImpact
	result["research_summary"] = response.ResearchSummary

	// Convertir arrays a strings separados por |
	if len(response.Findings) > 0 {
		findingsStr := ""
		for i, finding := range response.Findings {
			if i > 0 {
				findingsStr += "|"
			}
			findingsStr += finding
		}
		result["findings"] = findingsStr
	} else {
		result["findings"] = ""
	}

	if len(response.Results) > 0 {
		resultsStr := ""
		for i, result := range response.Results {
			if i > 0 {
				resultsStr += "|"
			}
			resultsStr += result
		}
		result["results"] = resultsStr
	} else {
		result["results"] = ""
	}

	return result, nil
}

// ExtractEntities extrae entidades (investigadores, facultades, grupos, etc.) usando BART generativo
// Implementa la interfaz Client
func (c *BARTClient) ExtractEntities(text string) (*ExtractedEntities, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	reqBody := ExtractEntitiesRequest{
		Text: text,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("error serializando petición: %w", err)
	}

	url := fmt.Sprintf("%s/extract/entities", c.baseURL)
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

	var response ExtractEntitiesResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("error decodificando respuesta: %w", err)
	}

	// Convertir a ExtractedEntities
	entities := &ExtractedEntities{
		Researchers:    response.Researchers,
		ResearchGroups: response.ResearchGroups,
		Faculties:      response.Faculties,
		Centers:        response.Centers,
		Organizations:  response.Organizations,
		Populations:    response.Populations,
	}

	return entities, nil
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
