package semantic

import (
	"crawler/pkg/ai"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// GeminiSemanticAnalyzer implementa el analizador semántico usando Gemini
type GeminiSemanticAnalyzer struct {
	aiClient ai.Client
	logger   Logger
}

// SemanticAnalysisResult contiene el resultado del análisis semántico estructurado
type SemanticAnalysisResult map[string]interface{}

// NewGeminiSemanticAnalyzer crea una nueva instancia del analizador
func NewGeminiSemanticAnalyzer(aiClient ai.Client, logger Logger) *GeminiSemanticAnalyzer {
	return &GeminiSemanticAnalyzer{
		aiClient: aiClient,
		logger:   logger,
	}
}

// Analyze analiza semánticamente un artículo
func (s *GeminiSemanticAnalyzer) Analyze(title, text, topic, source string) (SemanticAnalysisResult, error) {
	s.logger.Info("Iniciando análisis semántico con Gemini", "topic", topic)

	// Combinar título y texto
	fullText := fmt.Sprintf("%s. %s", title, text)

	// Truncar texto (límite de caracteres para ahorrar quota, ej: 20000 chars)
	truncatedText := s.truncateText(fullText, 20000)

	// Construir prompt
	prompt := s.buildPrompt(truncatedText, topic)

	// Generar análisis
	response, err := s.aiClient.GenerateContent(prompt)
	if err != nil {
		s.logger.Error("Error generando contenido con Gemini", err)
		return s.getEmptyStructure(topic), err
	}

	// Parsear JSON
	result, err := s.parseJSONResponse(response)
	if err != nil {
		s.logger.Error("Error parseando respuesta JSON de Gemini", err, "response", response[:min(len(response), 500)])
		return s.getEmptyStructure(topic), err
	}

	// Limpiar y validar estructura
	cleanedResult := s.cleanAndValidate(result, topic)
	s.logger.Info("Análisis semántico completado exitosamente")

	return cleanedResult, nil
}

// truncateText trunca el texto a un número máximo de caracteres
func (s *GeminiSemanticAnalyzer) truncateText(text string, maxChars int) string {
	if len(text) <= maxChars {
		return text
	}
	s.logger.Debug("Truncando texto", "original_len", len(text), "new_len", maxChars)
	return text[:maxChars]
}

// buildPrompt construye el prompt para Gemini
func (s *GeminiSemanticAnalyzer) buildPrompt(text, topic string) string {
	contentType := "other"
	if val, ok := TopicMapping[topic]; ok {
		contentType = val
	}

	specificSchema := SpecificSchemasExamples[contentType]
	if specificSchema == nil {
		specificSchema = map[string]interface{}{}
	}

	// Esquema base
	baseSchema := map[string]interface{}{
		"udea_link": map[string]interface{}{
			"has_direct_mention": false,
			"link_strength":      0.0,
			"link_type":          "",
			"evidence":           []string{},
		},
		"udea_entities": map[string]interface{}{
			"researchers":     []string{"Nombre del investigador 1", "Nombre del investigador 2"},
			"faculties":       []string{"Facultad de Ingeniería", "Facultad de Medicina"},
			"departments":     []string{},
			"research_groups": []string{"Grupo de Investigación XYZ"},
			"centers":         []string{},
			"administrators":  []string{},
			"students":        []string{},
		},
		"stakeholders": map[string]interface{}{
			"universities": []string{"Universidad Nacional"},
			"government":   []string{},
			"companies":    []string{},
			"ngos":         []string{},
			"communities":  []string{},
		},
		"impact": map[string]interface{}{
			"domains":                     []string{},
			"level":                       "",
			"scope":                       "",
			"time_horizon":                "",
			"description":                 "",
			"affected_groups":             []string{},
			"evidence":                    []string{},
			"has_quantitative_indicators": false,
			"quantitative_indicators":     []string{},
		},
		"specific_content": map[string]interface{}{
			"type": contentType,
			"data": specificSchema,
		},
	}

	schemaBytes, _ := json.MarshalIndent(baseSchema, "", "  ")

	prompt := fmt.Sprintf(`Eres un asistente experto en análisis de noticias sobre la Universidad de Antioquia. Tu tarea es extraer información estructurada en formato JSON válido. Debes seguir EXACTAMENTE el esquema proporcionado.

Analiza esta noticia que inicialmente fue clasificada como "%s" y extrae información estructurada.

Extrae la siguiente información en formato JSON:

%s

INSTRUCCIONES IMPORTANTES:
Tu tarea es EXTRAER información estructurada y evaluar el impacto del hecho descrito.

NOTICIA:
%s

INSTRUCCIONES GENERALES:
- NO inventes información.
- Si un campo no está explícitamente respaldado por el texto, déjalo vacío.
- Usa fragmentos textuales cortos como evidencia cuando corresponda.
- Responde ÚNICAMENTE con JSON válido, sin explicaciones adicionales.

CRITERIOS PARA EVALUAR IMPACTO:
- Dominio: económico, social, académico, ambiental, cultural, político.
- Alcance: local, regional, nacional o internacional.
- Nivel: bajo, medio o alto.
- Horizonte temporal: corto, mediano o largo plazo.

1. CONSIDERA que existe vínculo con la Universidad de Antioquia si ocurre al menos uno:
- La UdeA es mencionada explícitamente por nombre (has_direct_mention = true).
- La UdeA participa como operadora, organizadora o ejecutora.
- Funcionarios, directivos o programas institucionales de la UdeA son citados.

2. link_strength debe ser un número entre 0.0 y 1.0 (float).

3. FORMATO DE LISTAS: Todos los campos que son listas deben contener SOLO STRINGS SIMPLES.
   CORRECTO: "universities": ["Universidad Nacional", "Universidad de Medellín"]
   INCORRECTO: "universities": [{"name": "Universidad Nacional"}]

4. Solo llena los campos para los cuales encuentres información en el texto.
   - Usa [] para listas vacías.
   - Usa "" para strings vacíos.
   - Usa false para booleanos cuando no aplique.
   - Usa 0.0 para números cuando no hay vínculo.

Responde ÚNICAMENTE con el JSON válido.`, topic, string(schemaBytes), text)

	return prompt
}

// parseJSONResponse parsea la respuesta JSON de Gemini
func (s *GeminiSemanticAnalyzer) parseJSONResponse(responseText string) (map[string]interface{}, error) {
	responseText = strings.TrimSpace(responseText)

	// Limpiar bloques de código markdown
	if strings.HasPrefix(responseText, "```json") {
		responseText = responseText[7:]
	} else if strings.HasPrefix(responseText, "```") {
		responseText = responseText[3:]
	}
	responseText = strings.TrimSuffix(responseText, "```")
	responseText = strings.TrimSpace(responseText)

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(responseText), &result); err != nil {
		// Intento de fallback con regex
		return s.extractJSONFallback(responseText)
	}
	return result, nil
}

// extractJSONFallback intenta extraer JSON usando regex
func (s *GeminiSemanticAnalyzer) extractJSONFallback(text string) (map[string]interface{}, error) {
	jsonPattern := `\{[^{}]*(?:\{[^{}]*\}[^{}]*)*\}`
	re := regexp.MustCompile(jsonPattern)
	matches := re.FindAllString(text, -1)

	for _, match := range matches {
		var result map[string]interface{}
		if err := json.Unmarshal([]byte(match), &result); err == nil {
			return result, nil
		}
	}
	return nil, fmt.Errorf("no se pudo encontrar JSON válido en la respuesta")
}

// cleanAndValidate limpia y valida la estructura de datos
func (s *GeminiSemanticAnalyzer) cleanAndValidate(data map[string]interface{}, topic string) SemanticAnalysisResult {
	cleaned := s.getEmptyStructure(topic)

	// Helper para copiar campos si existen y tienen el tipo correcto
	copyField(data, cleaned, "udea_link")
	copyField(data, cleaned, "udea_entities")
	copyField(data, cleaned, "stakeholders")
	copyField(data, cleaned, "impact")
	copyField(data, cleaned, "specific_content")

	return cleaned
}

func copyField(source, dest map[string]interface{}, key string) {
	if val, ok := source[key]; ok {
		// Aquí se podría agregar validación más estricta recursiva si fuera necesario
		// Por ahora confiamos en que Gemini respetó la estructura general o que el marshaler lo manejará
		dest[key] = val
	}
}
func (s *GeminiSemanticAnalyzer) getEmptyStructure(topic string) SemanticAnalysisResult {
	contentType := "other"
	if val, ok := TopicMapping[topic]; ok {
		contentType = val
	}

	specificSchema := SpecificSchemasEmpty[contentType]
	if specificSchema == nil {
		specificSchema = map[string]interface{}{}
	}

	return SemanticAnalysisResult{
		"udea_link": map[string]interface{}{
			"has_direct_mention": false,
			"link_strength":      0.0,
			"link_type":          "",
			"evidence":           []string{},
		},
		"udea_entities": map[string]interface{}{
			"researchers":     []string{},
			"faculties":       []string{},
			"departments":     []string{},
			"research_groups": []string{},
			"centers":         []string{},
			"administrators":  []string{},
			"students":        []string{},
		},
		"stakeholders": map[string]interface{}{
			"universities": []string{},
			"government":   []string{},
			"companies":    []string{},
			"ngos":         []string{},
			"communities":  []string{},
		},
		"impact": map[string]interface{}{
			"domains":                     []string{},
			"level":                       "",
			"scope":                       "",
			"time_horizon":                "",
			"description":                 "",
			"affected_groups":             []string{},
			"evidence":                    []string{},
			"has_quantitative_indicators": false,
			"quantitative_indicators":     []string{},
		},
		"specific_content": map[string]interface{}{
			"type": contentType,
			"data": specificSchema,
		},
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
