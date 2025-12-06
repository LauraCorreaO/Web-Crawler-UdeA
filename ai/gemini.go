package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

var (
	geminiClient *genai.Client
	modelName    = "gemini-2.0-flash-lite"
)

func InitGemini(key string) error {
	fmt.Printf("DEBUG: API Key recibida: '%s' (length: %d)\n", key[:10]+"...", len(key))
	ctx := context.Background()

	if key == "" {
		return fmt.Errorf("API key no proporcionada")
	}

	client, err := genai.NewClient(ctx, option.WithAPIKey(key))
	if err != nil {
		return fmt.Errorf("error inicializando cliente Gemini: %w", err)
	}

	geminiClient = client
	return nil
}

func CloseGemini() {
	if geminiClient != nil {
		geminiClient.Close()
	}
}

func ExtractResearchInfo(text string) (map[string]string, error) {
	if geminiClient == nil {
		return nil, fmt.Errorf("cliente Gemini no inicializado")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	model := geminiClient.GenerativeModel(modelName)

	prompt := buildResearchPrompt(text)

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("error generando contenido: %w", err)
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("respuesta vacía de Gemini")
	}

	responseText := ""
	for _, part := range resp.Candidates[0].Content.Parts {
		if textPart, ok := part.(genai.Text); ok {
			responseText += string(textPart)
		}
	}

	result := parseResearchResponse(responseText)
	return result, nil
}

func buildResearchPrompt(text string) string {
	if len(text) > 8000 {
		text = text[:8000] + "..."
	}

	prompt := `Eres un experto en análisis de noticias sobre investigación científica. 
	Analiza el siguiente texto de una noticia y extrae información específica sobre investigación. Responde SOLO con un formato JSON válido sin markdown ni texto adicional, con las siguientes claves:
	{
  "study_description": "Descripción breve del estudio mencionado (o vacío si no hay)",
  "findings": ["hallazgo 1", "hallazgo 2", ...], // Array de hallazgos principales (máximo 5)
  "project": "Nombre o descripción del proyecto mencionado (o vacío si no hay)",
  "results": ["resultado 1", "resultado 2", ...], // Array de resultados mencionados (máximo 5)
  "social_impact": "Descripción del impacto social mencionado (o vacío si no hay)",
  "research_summary": "Resumen del aporte de la investigación en una sola frase (o vacío si no es sobre investigación)"
  }
  IMPORTANTE: 
  - Si el texto NO menciona investigación, todos los campos deben estar vacíos o ser arrays vacíos
  - Usa arrays vacíos [] si no hay elementos
  - Usa strings vacíos "" si no hay información
  - El research_summary debe ser una sola frase concisa
  - Todos los textos deben estar en español
  Texto a analizar:
  ` + text

	return prompt
}

type ResearchResponse struct {
	StudyDescription string   `json:"study_description"`
	Findings         []string `json:"findings"`
	Project          string   `json:"project"`
	Results          []string `json:"results"`
	SocialImpact     string   `json:"social_impact"`
	ResearchSummary  string   `json:"research_summary"`
}

func parseResearchResponse(responseText string) map[string]string {
	result := make(map[string]string)

	responseText = strings.TrimSpace(responseText)
	responseText = strings.TrimPrefix(responseText, "```json")
	responseText = strings.TrimPrefix(responseText, "```")
	responseText = strings.TrimSuffix(responseText, "```")
	responseText = strings.TrimSpace(responseText)

	var researchResp ResearchResponse
	if err := json.Unmarshal([]byte(responseText), &researchResp); err == nil {
		result["study_description"] = researchResp.StudyDescription
		result["project"] = researchResp.Project
		result["social_impact"] = researchResp.SocialImpact
		result["research_summary"] = researchResp.ResearchSummary
		result["findings"] = strings.Join(researchResp.Findings, "|")
		result["results"] = strings.Join(researchResp.Results, "|")
		return result
	}

	result["raw_response"] = responseText
	result["study_description"] = extractField(responseText, "study_description")
	result["project"] = extractField(responseText, "project")
	result["social_impact"] = extractField(responseText, "social_impact")
	result["research_summary"] = extractField(responseText, "research_summary")

	return result
}

func extractField(jsonText, field string) string {
	fieldWithQuote := `"` + field + `"`
	if !strings.Contains(jsonText, fieldWithQuote) {
		return ""
	}

	start := strings.Index(jsonText, fieldWithQuote)
	if start == -1 {
		return ""
	}

	colonIdx := strings.Index(jsonText[start:], ":")
	if colonIdx == -1 {
		return ""
	}

	valueStart := start + colonIdx + 1
	valueText := strings.TrimSpace(jsonText[valueStart:])

	if strings.HasPrefix(valueText, `"`) {
		valueText = valueText[1:]
		endQuote := strings.Index(valueText, `"`)
		if endQuote != -1 {
			return valueText[:endQuote]
		}
	}

	if strings.HasPrefix(valueText, "[") {
		valueText = valueText[1:]
		endBracket := strings.Index(valueText, "]")
		if endBracket != -1 {
			return valueText[:endBracket]
		}
	}

	end := len(valueText)
	if comma := strings.Index(valueText, ","); comma != -1 && comma < end {
		end = comma
	}
	if bracket := strings.Index(valueText, "}"); bracket != -1 && bracket < end {
		end = bracket
	}

	result := strings.TrimSpace(valueText[:end])
	result = strings.Trim(result, `"`)
	return result
}
