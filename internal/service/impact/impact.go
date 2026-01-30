package impact

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"fmt"
	"math"
	"strings"
	"time"
)

// ImpactService maneja el cálculo de impact scores
type ImpactService struct {
	semanticRepo  repository.SemanticArticleRepository
	sentimentRepo repository.SentimentAnalysisRepository // Necesario para calcular impact score
	impactRepo    repository.ImpactScoreRepository
	logger        Logger
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// CalculateResult contiene el resultado del cálculo
type CalculateResult struct {
	TotalProcessed  int
	TotalCalculated int
	Errors          []error
	Duration        time.Duration
}

// NewImpactService crea una nueva instancia del servicio de impact
func NewImpactService(
	semanticRepo repository.SemanticArticleRepository,
	sentimentRepo repository.SentimentAnalysisRepository,
	impactRepo repository.ImpactScoreRepository,
	logger Logger,
) *ImpactService {
	return &ImpactService{
		semanticRepo:  semanticRepo,
		sentimentRepo: sentimentRepo,
		impactRepo:    impactRepo,
		logger:        logger,
	}
}

// CalculateImpactScore calcula el score de impacto de un artículo semántico
func (s *ImpactService) CalculateImpactScore(
	ctx context.Context,
	semanticArticle *domain.SemanticArticle,
) (*domain.ImpactScore, error) {
	if semanticArticle == nil {
		return nil, fmt.Errorf("artículo semántico no puede ser nil")
	}

	// Obtener análisis de sentimiento del repositorio
	sentimentDoc, err := s.sentimentRepo.FindByHash(ctx, semanticArticle.ContentHash)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo análisis de sentimiento: %w", err)
	}

	score := domain.ImpactScore{
		Source:       semanticArticle.Source,
		CalculatedAt: time.Now(),
		Version:      "v1.0",
	}

	// 1. Relevancia con UdeA (30%)
	score.UdeARelevance = s.calculateUdeARelevance(semanticArticle)

	// 2. Impacto Temático (20%)
	score.ThematicImpact = s.calculateThematicImpact(semanticArticle)

	// 3. Sentiment Score (20%)
	if sentimentDoc != nil {
		score.SentimentScore = s.calculateSentimentComponentFromDoc(sentimentDoc.SentimentAnalysis)
	} else {
		// Si no hay análisis de sentimiento, usar valor por defecto
		score.SentimentScore = domain.ComponentScore{
			Weight:      0.20,
			Score:       50.0,
			Explanation: "Sin análisis de sentimiento disponible",
		}
	}

	// 4. Alcance del Medio (20%)
	score.MediaReach = s.calculateMediaReach(semanticArticle)

	// 5. Profundidad del Aporte (10%)
	score.ContributionDepth = s.calculateContributionDepth(semanticArticle)

	// Calcular score total (0-100)
	score.TotalScore =
		score.UdeARelevance.Score*score.UdeARelevance.Weight +
			score.ThematicImpact.Score*score.ThematicImpact.Weight +
			score.SentimentScore.Score*score.SentimentScore.Weight +
			score.MediaReach.Score*score.MediaReach.Weight +
			score.ContributionDepth.Score*score.ContributionDepth.Weight

	// Calcular métricas para IIS
	var sentimentAnalysis *domain.SentimentAnalysis
	if sentimentDoc != nil {
		sentimentAnalysis = &sentimentDoc.SentimentAnalysis
	}
	score.MediaExposure = s.calculateMediaExposure(semanticArticle, score)
	score.SentimentPolarity = s.calculateSentimentPolarity(sentimentAnalysis)
	score.PolicyInfluence = s.calculatePolicyInfluence(semanticArticle, sentimentAnalysis)
	score.EngagementScore = s.calculateEngagement(semanticArticle, sentimentAnalysis)

	// Calcular IIS (Integrated Impact Score)
	score.IIS =
		0.35*score.MediaExposure +
			0.25*score.SentimentPolarity +
			0.25*score.PolicyInfluence +
			0.15*score.EngagementScore

	return &score, nil
}

// CalculateAllImpactScores calcula los impact scores de todos los artículos semánticos
func (s *ImpactService) CalculateAllImpactScores(ctx context.Context) (*CalculateResult, error) {
	return s.CalculateBySource(ctx, "")
}

// CalculateBySource calcula los impact scores de artículos semánticos de un periódico específico
// Si source está vacío, procesa todos los artículos
func (s *ImpactService) CalculateBySource(ctx context.Context, source string) (*CalculateResult, error) {
	startTime := time.Now()
	result := &CalculateResult{
		Errors: []error{},
	}

	// Obtener artículos semánticos filtrados por source
	articles, err := s.semanticRepo.FindBySource(ctx, source, 10000)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo artículos semánticos: %w", err)
	}

	if source != "" {
		s.logger.Info("Iniciando cálculo de impact scores", "source", source, "total", len(articles))
	} else {
		s.logger.Info("Iniciando cálculo de impact scores", "total", len(articles))
	}

	for _, article := range articles {
		result.TotalProcessed++

		// Verificar si ya tiene impact score
		existing, err := s.impactRepo.FindByHash(ctx, article.ContentHash)
		if err != nil {
			s.logger.Error("Error verificando impact score existente", err, "hash", article.ContentHash)
			result.Errors = append(result.Errors, fmt.Errorf("error verificando %s: %w", article.URL, err))
			continue
		}

		if existing == nil || existing.ImpactScore.CalculatedAt.IsZero() {
			impactScore, err := s.CalculateImpactScore(ctx, article)
			if err != nil {
				s.logger.Error("Error calculando impact score", err, "hash", article.ContentHash)
				result.Errors = append(result.Errors, fmt.Errorf("error en %s: %w", article.URL, err))
				continue
			}

			// Crear documento de impact score
			impactDoc := &domain.ImpactScoreDocument{
				ContentHash: article.ContentHash,
				ImpactScore: *impactScore,
			}

			// Guardar en colección separada
			if err := s.impactRepo.Save(ctx, impactDoc); err != nil {
				s.logger.Error("Error guardando impact score", err, "hash", article.ContentHash)
				result.Errors = append(result.Errors, fmt.Errorf("error guardando %s: %w", article.URL, err))
				continue
			}

			result.TotalCalculated++
		} else {
			s.logger.Debug("Artículo ya tiene impact score calculado", "hash", article.ContentHash)
		}

		if result.TotalCalculated%10 == 0 {
			s.logger.Info("Progreso de cálculo de impact scores",
				"processed", result.TotalProcessed,
				"calculated", result.TotalCalculated)
		}
	}

	result.Duration = time.Since(startTime)
	return result, nil
}

func (s *ImpactService) calculateUdeARelevance(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.30,
		Factors: []string{},
	}

	score := 0.0
	maxScore := 100.0

	linkScore := article.UdeALink.LinkStrength * 40.0
	score += linkScore
	if linkScore > 0 {
		component.Factors = append(component.Factors,
			fmt.Sprintf("Vínculo UdeA: %.0f/40", linkScore))
	}

	if article.UdeALink.HasDirectMention {
		score += 30.0
		component.Factors = append(component.Factors, "Mención explícita: +30")
	}

	// Helper inline para contar elementos en listas dentro de mapas
	getCount := func(mapKey string) int {
		if val, ok := article.UdeaEntities[mapKey]; ok {
			if slice, ok := val.([]interface{}); ok {
				return len(slice)
			}
		}
		return 0
	}

	researchersCount := getCount("researchers")
	if researchersCount > 0 {
		researcherScore := math.Min(float64(researchersCount)*5.0, 15.0)
		score += researcherScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d investigadores: +%.0f", researchersCount, researcherScore))
	}

	groupsCount := getCount("research_groups")
	if groupsCount > 0 {
		groupScore := math.Min(float64(groupsCount)*5.0, 10.0)
		score += groupScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d grupos: +%.0f", groupsCount, groupScore))
	}

	facultiesCount := getCount("faculties")
	if facultiesCount > 0 {
		facultyScore := math.Min(float64(facultiesCount)*2.0, 5.0)
		score += facultyScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d facultades: +%.0f", facultiesCount, facultyScore))
	}

	component.Score = math.Min(score, maxScore)
	component.Explanation = fmt.Sprintf("Relevancia UdeA: %.1f/100 basado en menciones y vínculos institucionales", component.Score)

	return component
}

func (s *ImpactService) calculateThematicImpact(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	areaWeights := map[string]float64{
		"Salud":                90.0,
		"Medio ambiente":       80.0,
		"Ciencia y Tecnología": 75.0,
		"Educación":            70.0,
		"Sociedad":             65.0,
		"Política pública":     60.0,
		"Innovación":           55.0,
		"Cultura científica":   50.0,
	}

	score := 0.0
	categoriesFound := 0

	// Extraer categorías de Impact y SpecificContent
	var categories []string

	if val, ok := article.Impact["domains"].([]interface{}); ok {
		for _, v := range val {
			if str, ok := v.(string); ok {
				categories = append(categories, str)
			}
		}
	}

	if specificData, ok := article.SpecificContent["data"].(map[string]interface{}); ok {
		if val, ok := specificData["scientific_area"].(string); ok && val != "" {
			categories = append(categories, val)
		}
		if val, ok := specificData["administrative_domain"].(string); ok && val != "" {
			categories = append(categories, val)
		}
	}

	for _, category := range categories {
		// Normalizar categoría para buscar en el mapa
		found := false
		for k, weight := range areaWeights {
			if strings.Contains(strings.ToLower(category), strings.ToLower(k)) {
				score += weight
				categoriesFound++
				component.Factors = append(component.Factors,
					fmt.Sprintf("%s: %.0f", k, weight))
				found = true
				break
			}
		}
		if !found {
			// Si no coincide exactamente, buscar coincidencia parcial inversa
			// (Si la categoría del artículo contiene la clave del mapa)
		}
	}

	if categoriesFound > 0 {
		score = score / float64(categoriesFound)
	} else {
		score = 30.0
		component.Factors = append(component.Factors, "Sin categoría específica: 30")
	}

	if categoriesFound > 2 {
		bonus := math.Min(float64(categoriesFound-2)*5.0, 10.0)
		score += bonus
		component.Factors = append(component.Factors,
			fmt.Sprintf("Interdisciplinario: +%.0f", bonus))
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Impacto temático: %.1f/100 basado en %d áreas relevantes", component.Score, categoriesFound)

	return component
}

func (s *ImpactService) calculateSentimentComponentFromDoc(sentiment domain.SentimentAnalysis) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}
	score := 50.0

	switch sentiment.OverallSentiment {
	case "positive":
		score = 50.0 + (sentiment.SentimentScore * 50.0)
		component.Factors = append(component.Factors,
			fmt.Sprintf("Sentimiento positivo: %.1f", score))
	case "negative":
		score = 50.0 + (math.Abs(sentiment.SentimentScore) * 30.0)
		component.Factors = append(component.Factors,
			fmt.Sprintf("Sentimiento negativo (visibilidad): %.1f", score))
	case "neutral":
		score = 50.0
		component.Factors = append(component.Factors, "Sentimiento neutral: 50")
	}

	if sentiment.IsCrisis {
		score += 10.0
		component.Factors = append(component.Factors, "Crisis identificada: +10")
	}

	if sentiment.IsBreakthrough {
		score += 15.0
		component.Factors = append(component.Factors, "Avance científico: +15")
	}

	if sentiment.RequiresAction {
		score += 10.0
		component.Factors = append(component.Factors, "Requiere acción: +10")
	}

	if sentiment.HealthImpact.Sentiment == "positive" {
		score += 10.0
		component.Factors = append(component.Factors, "Impacto positivo en salud: +10")
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Sentimiento: %.1f/100 - %s con confianza %.0f%%",
		component.Score, sentiment.OverallSentiment, sentiment.Confidence*100)

	return component
}

func (s *ImpactService) calculateMediaReach(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	mediaScores := map[string]float64{
		"El Tiempo":     90.0,
		"El Colombiano": 75.0,
		"El Espectador": 85.0,
		"Semana":        80.0,
		"RCN":           85.0,
		"Caracol":       85.0,
	}

	source := article.Source
	score := 50.0

	for media, mediaScore := range mediaScores {
		if strings.Contains(strings.ToLower(source), strings.ToLower(media)) {
			score = mediaScore
			component.Factors = append(component.Factors,
				fmt.Sprintf("Medio: %s (%.0f)", media, mediaScore))
			break
		}
	}

	if score == 50.0 {
		component.Factors = append(component.Factors,
			fmt.Sprintf("Medio regional: %s (50)", source))
	}

	component.Score = score
	component.Explanation = fmt.Sprintf("Alcance mediático: %.1f/100 basado en la relevancia del medio", component.Score)

	return component
}

func (s *ImpactService) calculateContributionDepth(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.10,
		Factors: []string{},
	}

	score := 0.0

	// Extraer datos del mapa de contenido específico (si es de tipo research)
	var researchTopic, objective string
	var keyResults []string

	if specificData, ok := article.SpecificContent["data"].(map[string]interface{}); ok {
		if val, ok := specificData["research_topic"].(string); ok {
			researchTopic = val
		}
		if val, ok := specificData["objective"].(string); ok {
			objective = val
		}
		if val, ok := specificData["key_results"].([]interface{}); ok {
			for _, v := range val {
				if str, ok := v.(string); ok {
					keyResults = append(keyResults, str)
				}
			}
		}
	}

	// Extraer datos de impacto
	impactDescription := ""
	impactDomains := []string{}
	if val, ok := article.Impact["description"].(string); ok {
		impactDescription = val
	}
	if val, ok := article.Impact["domains"].([]interface{}); ok {
		for _, v := range val {
			if str, ok := v.(string); ok {
				impactDomains = append(impactDomains, str)
			}
		}
	}

	// Evaluar Descripción / TEMA
	if researchTopic != "" {
		score += 15.0
		component.Factors = append(component.Factors, "Tema de investigación identificado: +15")
	}

	// Evaluar Hallazgos / Resultados Clave
	if len(keyResults) > 0 {
		findingScore := math.Min(float64(len(keyResults))*5.0, 15.0)
		score += findingScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d resultados clave: +%.0f", len(keyResults), findingScore))
	}

	// Evaluar Objetivo / Resumen
	if objective != "" {
		score += 10.0
		component.Factors = append(component.Factors, "Objetivo definido: +10")
	}

	// Calcular entidades totales desde los mapas UdeaEntities y Stakeholders
	totalEntities := 0

	// Contar de UdeaEntities
	if article.UdeaEntities != nil {
		for _, v := range article.UdeaEntities {
			if slice, ok := v.([]interface{}); ok {
				totalEntities += len(slice)
			}
		}
	}

	// Contar de Stakeholders
	if article.Stakeholders != nil {
		for _, v := range article.Stakeholders {
			if slice, ok := v.([]interface{}); ok {
				totalEntities += len(slice)
			}
		}
	}

	if totalEntities > 0 {
		entityScore := math.Min(float64(totalEntities)*3.0, 30.0)
		score += entityScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d entidades identificadas: +%.0f", totalEntities, entityScore))
	}

	if article.UdeALink.HasScientificOutput {
		score += 15.0
		component.Factors = append(component.Factors, "Producción científica: +15")
	}

	// Evaluar Impacto Social
	hasSocialImpact := false
	if impactDescription != "" {
		hasSocialImpact = true
	}
	for _, domain := range impactDomains {
		if strings.Contains(strings.ToLower(domain), "social") || strings.Contains(strings.ToLower(domain), "sociedad") {
			hasSocialImpact = true
			break
		}
	}

	if hasSocialImpact {
		score += 15.0
		component.Factors = append(component.Factors, "Impacto social identificado: +15")
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Profundidad: %.1f/100 basado en nivel de detalle y análisis", component.Score)

	return component
}

func (s *ImpactService) calculateMediaExposure(article *domain.SemanticArticle, score domain.ImpactScore) float64 {
	exposure := (score.MediaReach.Score * 0.6) + (score.UdeARelevance.Score * 0.4)
	return math.Min(exposure, 100.0)
}

func (s *ImpactService) calculateSentimentPolarity(sentiment *domain.SentimentAnalysis) float64 {
	if sentiment == nil {
		return 50.0 // Valor por defecto si no hay análisis
	}

	switch sentiment.OverallSentiment {
	case "positive":
		return 70.0 + (sentiment.SentimentScore * 30.0)
	case "neutral":
		return 50.0
	case "negative":
		return 30.0 + (math.Abs(sentiment.SentimentScore) * 20.0)
	default:
		return 50.0
	}
}

func (s *ImpactService) calculatePolicyInfluence(article *domain.SemanticArticle, sentiment *domain.SentimentAnalysis) float64 {
	score := 0.0

	if sentiment != nil && sentiment.RequiresAction {
		score += 30.0
	}

	// Verificar categoría de Política pública en Impact Domains
	if val, ok := article.Impact["domains"].([]interface{}); ok {
		for _, v := range val {
			if str, ok := v.(string); ok {
				if strings.Contains(strings.ToLower(str), "política") || strings.Contains(strings.ToLower(str), "policy") {
					score += 25.0
					break
				}
			}
		}
	}

	govKeywords := []string{"ministerio", "gobierno", "alcaldía", "gobernación", "congreso"}
	text := strings.ToLower(article.Text)
	for _, keyword := range govKeywords {
		if strings.Contains(text, keyword) {
			score += 5.0
			if score >= 20.0 {
				break
			}
		}
	}

	if sentiment != nil && (sentiment.SocialImpact.Sentiment == "positive" ||
		sentiment.SocialImpact.Sentiment == "negative") {
		score += 25.0
	}

	return math.Min(score, 100.0)
}

func (s *ImpactService) calculateEngagement(article *domain.SemanticArticle, sentiment *domain.SentimentAnalysis) float64 {
	score := 0.0

	if sentiment == nil {
		return score
	}

	if sentiment.IsCrisis {
		score += 30.0
	}

	if sentiment.IsBreakthrough {
		score += 25.0
	}

	emotionCount := len(sentiment.Emotions)
	if emotionCount > 0 {
		emotionScore := math.Min(float64(emotionCount)*7.0, 20.0)
		score += emotionScore
	}

	// Verificar poblaciones en Stakeholders
	populationCount := 0
	if article.Stakeholders != nil {
		if communities, ok := article.Stakeholders["communities"].([]interface{}); ok {
			populationCount = len(communities)
		}
	}

	if populationCount > 0 {
		popScore := math.Min(float64(populationCount)*5.0, 15.0)
		score += popScore
	}

	if len(article.Text) > 2000 {
		score += 10.0
	}

	return math.Min(score, 100.0)
}
