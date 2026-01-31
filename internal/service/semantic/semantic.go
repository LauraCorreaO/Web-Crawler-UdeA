package semantic

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"crawler/pkg/ai"
	"fmt"
	"time"
)

// SemanticService maneja la extracción de información semántica
type SemanticService struct {
	cleanedArticleRepo repository.CleanedArticleRepository
	semanticRepo       repository.SemanticArticleRepository
	aiClient           ai.Client
	logger             Logger
	analyzer           *GeminiSemanticAnalyzer
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// ExtractResult contiene el resultado de la extracción
type ExtractResult struct {
	TotalProcessed int
	TotalExtracted int
	Errors         []error
	Duration       time.Duration
}

// NewSemanticService crea una nueva instancia del servicio semántico
func NewSemanticService(
	cleanedArticleRepo repository.CleanedArticleRepository,
	semanticRepo repository.SemanticArticleRepository,
	aiClient ai.Client,
	logger Logger,
) *SemanticService {
	return &SemanticService{
		cleanedArticleRepo: cleanedArticleRepo,
		semanticRepo:       semanticRepo,
		aiClient:           aiClient,
		logger:             logger,
		analyzer:           NewGeminiSemanticAnalyzer(aiClient, logger),
	}
}

// ExtractSemanticInfo extrae información semántica de un artículo limpiado
func (s *SemanticService) ExtractSemanticInfo(
	ctx context.Context,
	cleanedArticle *domain.CleanedArticle,
) (*domain.SemanticArticle, error) {
	if cleanedArticle == nil {
		return nil, fmt.Errorf("artículo limpiado no puede ser nil")
	}

	semantic := &domain.SemanticArticle{
		Title:          cleanedArticle.Title,
		Text:           cleanedArticle.Text,
		Date:           cleanedArticle.Date,
		DateNormalized: cleanedArticle.DateNormalized,
		URL:            cleanedArticle.URL,
		Source:         cleanedArticle.Source,
		Language:       cleanedArticle.Language,
		ContentHash:    cleanedArticle.ContentHash,
		ExtractedAt:    time.Now(),
	}

	// Extraer información semántica usando SOLO Gemini
	if s.aiClient != nil && s.analyzer != nil {
		analysis, err := s.analyzer.Analyze(cleanedArticle.Title, cleanedArticle.Text, cleanedArticle.Tema, cleanedArticle.Source)
		if err != nil {
			s.logger.Error("Error en análisis semántico con Gemini", err, "url", cleanedArticle.URL)
			// Retornar estructura básica si falla Gemini
		} else {
			// Mapear resultados
			s.mapAnalysisToSemantic(semantic, analysis)
		}
	} else {
		s.logger.Debug("Cliente Gemini no disponible, saltando análisis")
	}

	return semantic, nil
}

// mapAnalysisToSemantic mapea los resultados del analizador al struct SemanticArticle
func (s *SemanticService) mapAnalysisToSemantic(semantic *domain.SemanticArticle, analysis SemanticAnalysisResult) {
	// Mapear UdeA Link
	if linkData, ok := analysis["udea_link"].(map[string]interface{}); ok {
		if hasMention, ok := linkData["has_direct_mention"].(bool); ok {
			semantic.UdeALink.HasDirectMention = hasMention
		}
		if hasRes, ok := linkData["has_researcher_mention"].(bool); ok {
			semantic.UdeALink.HasResearcherMention = hasRes
		}
		if hasGroup, ok := linkData["has_group_mention"].(bool); ok {
			semantic.UdeALink.HasGroupMention = hasGroup
		}
		if hasRole, ok := linkData["has_institutional_role"].(bool); ok {
			semantic.UdeALink.HasInstitutionalRole = hasRole
		}
		if hasOutput, ok := linkData["has_scientific_output"].(bool); ok {
			semantic.UdeALink.HasScientificOutput = hasOutput
		}
		if strength, ok := linkData["link_strength"].(float64); ok {
			semantic.UdeALink.LinkStrength = strength
		}
		if evidence, ok := linkData["evidence"]; ok {
			semantic.UdeALink.LinkReasons = toStringSlice(evidence)
		}
		// Completar otros campos de UdeA Link si es necesario basándose en evidence o data
	}

	// Mapear Entidades (Estructura completa)
	if entities, ok := analysis["udea_entities"].(map[string]interface{}); ok {
		semantic.UdeaEntities = entities
	}

	// (Bloque Mapear Entidades eliminado: campos redundantes removidos del struct)

	// Mapear Stakeholders a las listas generales del struct
	if stakeholders, ok := analysis["stakeholders"].(map[string]interface{}); ok {
		semantic.Stakeholders = stakeholders // Guardar estructura completa
	}

	// Mapear Contenido Específico
	if specific, ok := analysis["specific_content"].(map[string]interface{}); ok {
		semantic.SpecificContent = specific

		// Intentar mapear áreas científicas si existen en el contenido específico
		if data, ok := specific["data"].(map[string]interface{}); ok {
			if _, ok := data["scientific_area"].(string); ok {
				// Ya no se mapea a ScientificAreas (campo eliminado)
			}
		}
	}

	// Mapear Impacto
	if impact, ok := analysis["impact"].(map[string]interface{}); ok {
		semantic.Impact = impact
	}
}

// Helper para convertir interface{} a []string
func toStringSlice(val interface{}) []string {
	if slice, ok := val.([]interface{}); ok {
		result := make([]string, 0, len(slice))
		for _, v := range slice {
			if s, ok := v.(string); ok && s != "" {
				result = append(result, s)
			}
		}
		return result
	} else if slice, ok := val.([]string); ok {
		return slice
	}
	return []string{}
}

//Borrar
// // Helper para unir listas sin duplicados
// func appendUnique(slice []string, toAdd []string) []string {
// 	inputMap := make(map[string]bool)
// 	for _, val := range slice {
// 		inputMap[val] = true
// 	}
// 	for _, val := range toAdd {
// 		if !inputMap[val] {
// 			slice = append(slice, val)
// 		}
// 	}
// 	return slice
// }

// ExtractAllSemanticInfo procesa todos los artículos limpiados
func (s *SemanticService) ExtractAllSemanticInfo(ctx context.Context) (*ExtractResult, error) {
	return s.ExtractBySource(ctx, "", "")
}

// ExtractBySource procesa artículos limpiados de un periódico específico
// Si source está vacío, procesa todos los artículos
// Si theme está vacío o es "Investigación", filtra por tema="Investigación" por defecto
// Si theme es "all", procesa todos los temas sin filtrar
// Si theme tiene otro valor, usa ese tema para filtrar
func (s *SemanticService) ExtractBySource(ctx context.Context, source string, theme string) (*ExtractResult, error) {
	startTime := time.Now()
	result := &ExtractResult{
		Errors: []error{},
	}

	// Si theme está vacío, usar "Investigación" por defecto
	useThemeFilter := true
	if theme == "" {
		theme = "Investigación"
	} else if theme == "all" {
		useThemeFilter = false
	}

	// Obtener artículos limpiados filtrados por source y/o theme
	var articles []*domain.CleanedArticle
	var err error
	if useThemeFilter {
		if source != "" {
			articles, err = s.cleanedArticleRepo.FindBySourceAndTheme(ctx, source, theme, 10000)
			s.logger.Info("Iniciando extracción semántica", "source", source, "theme", theme, "total", len(articles))
		} else {
			articles, err = s.cleanedArticleRepo.FindByTheme(ctx, theme, 10000)
			s.logger.Info("Iniciando extracción semántica", "theme", theme, "total", len(articles))
		}
	} else {
		// No filtrar por tema (theme="all")
		if source != "" {
			articles, err = s.cleanedArticleRepo.FindBySource(ctx, source, 10000)
			s.logger.Info("Iniciando extracción semántica", "source", source, "total", len(articles))
		} else {
			articles, err = s.cleanedArticleRepo.GetAll(ctx, 10000, 0)
			s.logger.Info("Iniciando extracción semántica", "total", len(articles))
		}
	}

	if err != nil {
		return nil, fmt.Errorf("error obteniendo artículos limpiados: %w", err)
	}

	for _, article := range articles {
		result.TotalProcessed++

		// Verificar si ya existe
		existing, err := s.semanticRepo.FindByHash(ctx, article.ContentHash)
		if err == nil && existing != nil {
			s.logger.Debug("Artículo ya procesado", "hash", article.ContentHash)
			continue
		}

		// Extraer información semántica
		semantic, err := s.ExtractSemanticInfo(ctx, article)
		if err != nil {
			s.logger.Error("Error extrayendo información semántica", err, "url", article.URL)
			result.Errors = append(result.Errors, fmt.Errorf("error en %s: %w", article.URL, err))
			continue
		}

		// Guardar
		if err := s.semanticRepo.Save(ctx, semantic); err != nil {
			s.logger.Error("Error guardando artículo semántico", err, "url", semantic.URL)
			result.Errors = append(result.Errors, fmt.Errorf("error guardando %s: %w", semantic.URL, err))
			continue
		}

		result.TotalExtracted++

		if result.TotalExtracted%10 == 0 {
			s.logger.Info("Progreso de extracción",
				"processed", result.TotalProcessed,
				"extracted", result.TotalExtracted)
		}

		// Pequeña pausa para no sobrecargar AI
		time.Sleep(2 * time.Second)
	}

	result.Duration = time.Since(startTime)
	s.logger.Info("Extracción semántica completada",
		"processed", result.TotalProcessed,
		"extracted", result.TotalExtracted,
		"errors", len(result.Errors),
		"duration", result.Duration)

	return result, nil
}
