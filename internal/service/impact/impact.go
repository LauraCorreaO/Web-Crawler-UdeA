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
	sentimentRepo repository.SentimentAnalysisRepository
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

	// Obtener análisis de sentimiento
	sentimentDoc, err := s.sentimentRepo.FindByHash(ctx, semanticArticle.ContentHash)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo análisis de sentimiento: %w", err)
	}

	score := domain.ImpactScore{
		Source:       semanticArticle.Source,
		CalculatedAt: time.Now(),
		Version:      "v2.0", // Nueva versión simplificada
	}

	// 1. Relevancia con UdeA (30%)
	score.UdeARelevance = s.calculateUdeARelevance(semanticArticle)

	// 2. Impacto Temático (20%)
	score.ThematicImpact = s.calculateThematicImpact(semanticArticle)

	// 3. Sentiment Score (20%)
	if sentimentDoc != nil {
		score.SentimentScore = s.calculateSentimentComponent(sentimentDoc.SentimentAnalysis)
	} else {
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

// CalculateBySource calcula los impact scores de artículos de un periódico específico
func (s *ImpactService) CalculateBySource(ctx context.Context, source string) (*CalculateResult, error) {
	startTime := time.Now()
	result := &CalculateResult{
		Errors: []error{},
	}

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

			impactDoc := &domain.ImpactScoreDocument{
				ContentHash: article.ContentHash,
				ImpactScore: *impactScore,
			}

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

// ========== COMPONENTES DEL SCORE ==========

func (s *ImpactService) calculateUdeARelevance(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.30,
		Factors: []string{},
	}

	score := 0.0

	// 1. Link strength (40 puntos)
	linkScore := article.UdeALink.LinkStrength * 40.0
	score += linkScore
	if linkScore > 0 {
		component.Factors = append(component.Factors,
			fmt.Sprintf("Vínculo UdeA: %.0f/40", linkScore))
	}

	// 2. Mención directa (30 puntos)
	if article.UdeALink.HasDirectMention {
		score += 30.0
		component.Factors = append(component.Factors, "Mención explícita: +30")
	}

	// 3. Investigadores (15 puntos max)
	researchersCount := getSliceCount(article.UdeaEntities, "researchers")
	if researchersCount > 0 {
		researcherScore := math.Min(float64(researchersCount)*5.0, 15.0)
		score += researcherScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d investigadores: +%.0f", researchersCount, researcherScore))
	}

	// 4. Grupos de investigación (10 puntos max)
	groupsCount := getSliceCount(article.UdeaEntities, "research_groups")
	if groupsCount > 0 {
		groupScore := math.Min(float64(groupsCount)*5.0, 10.0)
		score += groupScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d grupos: +%.0f", groupsCount, groupScore))
	}

	// 5. Facultades (5 puntos max)
	facultiesCount := getSliceCount(article.UdeaEntities, "faculties")
	if facultiesCount > 0 {
		facultyScore := math.Min(float64(facultiesCount)*2.0, 5.0)
		score += facultyScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d facultades: +%.0f", facultiesCount, facultyScore))
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Relevancia UdeA: %.1f/100 basado en menciones y vínculos", component.Score)

	return component
}

func (s *ImpactService) calculateThematicImpact(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	areaWeights := map[string]float64{
		"salud":          90.0,
		"health":         90.0,
		"medio ambiente": 80.0,
		"environment":    80.0,
		"ciencia":        75.0,
		"tecnología":     75.0,
		"educación":      70.0,
		"social":         65.0,
		"política":       60.0,
		"innovación":     55.0,
		"cultura":        50.0,
	}

	score := 0.0
	categoriesFound := 0
	var categories []string

	// Extraer categorías de Impact domains
	if domains, ok := article.Impact["domains"].([]interface{}); ok {
		for _, v := range domains {
			if str, ok := v.(string); ok {
				categories = append(categories, str)
			}
		}
	}

	// Extraer del SpecificContent
	if specificData, ok := article.SpecificContent["data"].(map[string]interface{}); ok {
		if area, ok := specificData["scientific_area"].(string); ok && area != "" {
			categories = append(categories, area)
		}
	}

	// Calcular score por categorías
	for _, category := range categories {
		categoryLower := strings.ToLower(category)
		for key, weight := range areaWeights {
			if strings.Contains(categoryLower, key) {
				score += weight
				categoriesFound++
				component.Factors = append(component.Factors,
					fmt.Sprintf("%s: %.0f", category, weight))
				break
			}
		}
	}

	if categoriesFound > 0 {
		score = score / float64(categoriesFound)
	} else {
		score = 30.0
		component.Factors = append(component.Factors, "Sin categoría específica: 30")
	}

	// Bonus interdisciplinario
	if categoriesFound > 2 {
		bonus := math.Min(float64(categoriesFound-2)*5.0, 10.0)
		score += bonus
		component.Factors = append(component.Factors,
			fmt.Sprintf("Interdisciplinario: +%.0f", bonus))
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Impacto temático: %.1f/100 basado en %d áreas", component.Score, categoriesFound)

	return component
}

func (s *ImpactService) calculateSentimentComponent(sentiment domain.SentimentAnalysis) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	score := 50.0 // Base neutral

	// Ajustar según sentimiento
	switch sentiment.OverallSentiment {
	case "positive":
		// sentiment_score: 0 a 1 → score: 50 a 100
		score = 50.0 + (sentiment.SentimentScore * 50.0)
		component.Factors = append(component.Factors,
			fmt.Sprintf("Positivo (%.2f, conf: %.0f%%)",
				sentiment.SentimentScore, sentiment.Confidence*100))

	case "negative":
		// sentiment_score: -1 a 0 → score: 30 a 50
		// Negatividad también genera visibilidad
		score = 50.0 + (sentiment.SentimentScore * 20.0)
		component.Factors = append(component.Factors,
			fmt.Sprintf("Negativo (%.2f, conf: %.0f%%)",
				sentiment.SentimentScore, sentiment.Confidence*100))

	case "neutral":
		score = 50.0
		component.Factors = append(component.Factors,
			fmt.Sprintf("Neutral (conf: %.0f%%)", sentiment.Confidence*100))
	}

	// Bonus por impactos específicos
	if sentiment.HealthImpact.Sentiment == "positive" {
		score += 10.0
		component.Factors = append(component.Factors, "Impacto salud +: +10")
	} else if sentiment.HealthImpact.Sentiment == "negative" {
		score += 5.0
		component.Factors = append(component.Factors, "Preocupación salud: +5")
	}

	if sentiment.SocialImpact.Sentiment == "positive" {
		score += 10.0
		component.Factors = append(component.Factors, "Impacto social +: +10")
	} else if sentiment.SocialImpact.Sentiment == "negative" {
		score += 5.0
		component.Factors = append(component.Factors, "Preocupación social: +5")
	}

	if sentiment.EconomicImpact.Sentiment == "positive" {
		score += 10.0
		component.Factors = append(component.Factors, "Impacto económico +: +10")
	} else if sentiment.EconomicImpact.Sentiment == "negative" {
		score += 5.0
		component.Factors = append(component.Factors, "Preocupación económica: +5")
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Sentimiento: %.1f/100 - %s",
		component.Score, sentiment.OverallSentiment)

	return component
}

func (s *ImpactService) calculateMediaReach(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	mediaScores := map[string]float64{
		"el tiempo":     90.0,
		"el espectador": 85.0,
		"el colombiano": 75.0,
		"semana":        80.0,
		"rcn":           85.0,
		"caracol":       85.0,
		"blu radio":     75.0,
		"teleantioquia": 65.0,
		"la república":  70.0,
		"infobae":       75.0,
	}

	sourceLower := strings.ToLower(article.Source)
	score := 50.0 // Default para medios no listados

	for media, mediaScore := range mediaScores {
		if strings.Contains(sourceLower, media) {
			score = mediaScore
			component.Factors = append(component.Factors,
				fmt.Sprintf("Medio: %s (%.0f)", article.Source, mediaScore))
			break
		}
	}

	if score == 50.0 {
		component.Factors = append(component.Factors,
			fmt.Sprintf("Medio regional: %s (50)", article.Source))
	}

	component.Score = score
	component.Explanation = fmt.Sprintf("Alcance: %.1f/100", component.Score)

	return component
}

func (s *ImpactService) calculateContributionDepth(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.10,
		Factors: []string{},
	}

	score := 0.0

	// Extraer datos de investigación
	var keyResults []string
	var researchTopic, objective string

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

	// 1. Tema de investigación (15 puntos)
	if researchTopic != "" {
		score += 15.0
		component.Factors = append(component.Factors, "Tema definido: +15")
	}

	// 2. Resultados clave (15 puntos max)
	if len(keyResults) > 0 {
		resultsScore := math.Min(float64(len(keyResults))*5.0, 15.0)
		score += resultsScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d resultados: +%.0f", len(keyResults), resultsScore))
	}

	// 3. Objetivo (10 puntos)
	if objective != "" {
		score += 10.0
		component.Factors = append(component.Factors, "Objetivo: +10")
	}

	// 4. Entidades involucradas (30 puntos max)
	totalEntities := 0
	if article.UdeaEntities != nil {
		for _, v := range article.UdeaEntities {
			if slice, ok := v.([]interface{}); ok {
				totalEntities += len(slice)
			}
		}
	}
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
			fmt.Sprintf("%d entidades: +%.0f", totalEntities, entityScore))
	}

	// 5. Producción científica (15 puntos)
	if article.UdeALink.HasScientificOutput {
		score += 15.0
		component.Factors = append(component.Factors, "Output científico: +15")
	}

	// 7. Impacto económico (Bonus 15 puntos)
	if econImpact, ok := article.Impact["economic_impact"].(map[string]interface{}); ok {
		if hasMoney, ok := econImpact["has_monetary_values"].(bool); ok && hasMoney {
			score += 10.0
		}
		if jobs, ok := econImpact["jobs_created_or_affected"].(float64); ok && jobs > 0 {
			score += 5.0
		}
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Profundidad: %.1f/100", component.Score)

	return component
}

// ========== MÉTRICAS IIS ==========

func (s *ImpactService) calculateMediaExposure(article *domain.SemanticArticle, score domain.ImpactScore) float64 {
	exposure := (score.MediaReach.Score * 0.6) + (score.UdeARelevance.Score * 0.4)
	return math.Min(exposure, 100.0)
}

func (s *ImpactService) calculateSentimentPolarity(sentiment *domain.SentimentAnalysis) float64 {
	if sentiment == nil {
		return 50.0
	}

	// Convertir sentiment_score (-1 a 1) a escala 0-100
	// -1 → 0, 0 → 50, 1 → 100
	polarity := 50.0 + (sentiment.SentimentScore * 50.0)

	// Ajustar por confianza
	polarity = (polarity * sentiment.Confidence) + (50.0 * (1.0 - sentiment.Confidence))

	return math.Max(0.0, math.Min(polarity, 100.0))
}

func (s *ImpactService) calculatePolicyInfluence(article *domain.SemanticArticle, sentiment *domain.SentimentAnalysis) float64 {
	score := 0.0

	// 1. Dominio de política pública (30 puntos)
	if domains, ok := article.Impact["domains"].([]interface{}); ok {
		for _, v := range domains {
			if str, ok := v.(string); ok {
				lowerStr := strings.ToLower(str)
				if strings.Contains(lowerStr, "política") ||
					strings.Contains(lowerStr, "policy") ||
					strings.Contains(lowerStr, "público") {
					score += 30.0
					break
				}
			}
		}
	}

	// 2. Menciones de gobierno (20 puntos max)
	govKeywords := []string{
		"ministerio", "gobierno", "alcaldía", "gobernación",
		"congreso", "senado", "cámara", "ley", "decreto",
		"política pública", "normativa", "regulación",
	}
	textLower := strings.ToLower(article.Text)
	govMentions := 0
	for _, keyword := range govKeywords {
		if strings.Contains(textLower, keyword) {
			govMentions++
		}
	}
	if govMentions > 0 {
		score += math.Min(float64(govMentions)*4.0, 20.0)
	}

	// 3. Stakeholders gubernamentales (25 puntos)
	if article.Stakeholders != nil {
		if gov, ok := article.Stakeholders["government"].([]interface{}); ok && len(gov) > 0 {
			score += 25.0
		}
	}

	// 4. Impacto social significativo (25 puntos)
	if sentiment != nil {
		if sentiment.SocialImpact.Sentiment == "positive" ||
			sentiment.SocialImpact.Sentiment == "negative" {
			score += 25.0
		}
	}

	// 5. Métricas de alcance (Bonus 20 puntos)
	reachPoints := 0.0
	if reach, ok := article.Impact["reach_metrics"].(map[string]interface{}); ok {
		if muns, ok := reach["municipalities_covered"].(float64); ok && muns > 1 {
			reachPoints += math.Min(muns*2.0, 10.0)
		}
		if depts, ok := reach["departments_covered"].(float64); ok && depts > 0 {
			reachPoints += math.Min(depts*5.0, 10.0)
		}
		if insts, ok := reach["institutions_involved"].(float64); ok && insts > 1 {
			reachPoints += math.Min(insts*2.0, 10.0)
		}
	}
	score += math.Min(reachPoints, 20.0)

	return math.Min(score, 100.0)
}

func (s *ImpactService) calculateEngagement(article *domain.SemanticArticle, sentiment *domain.SentimentAnalysis) float64 {
	score := 0.0

	if sentiment == nil {
		if len(article.Text) > 2000 {
			score += 20.0
		}
		return score
	}

	// 1. Impactos múltiples (40 puntos max)
	impactsCount := 0
	if sentiment.HealthImpact.Sentiment != "neutral" {
		impactsCount++
	}
	if sentiment.SocialImpact.Sentiment != "neutral" {
		impactsCount++
	}
	if sentiment.EconomicImpact.Sentiment != "neutral" {
		impactsCount++
	}

	if impactsCount > 0 {
		score += math.Min(float64(impactsCount)*15.0, 40.0)
	}

	// 2. Polaridad fuerte (30 puntos)
	sentimentStrength := math.Abs(sentiment.SentimentScore)
	if sentimentStrength > 0.5 {
		score += 30.0
	} else if sentimentStrength > 0.3 {
		score += 20.0
	} else if sentimentStrength > 0.1 {
		score += 10.0
	}

	// 3. Poblaciones afectadas y métricas (20 puntos)
	populationPoints := 0.0

	// Verificar Stakeholders (método antiguo/respaldo)
	stakeholderPopCount := 0
	if article.Stakeholders != nil {
		if communities, ok := article.Stakeholders["communities"].([]interface{}); ok {
			stakeholderPopCount += len(communities)
		}
		if ngos, ok := article.Stakeholders["ngos"].([]interface{}); ok {
			stakeholderPopCount += len(ngos)
		}
	}
	if stakeholderPopCount > 0 {
		populationPoints += math.Min(float64(stakeholderPopCount)*7.0, 15.0)
	}

	// Verificar métricas granulares de Impacto (nuevo)
	if popImpact, ok := article.Impact["population_impact"].(map[string]interface{}); ok {
		if hasMetrics, ok := popImpact["has_population_metrics"].(bool); ok && hasMetrics {
			populationPoints += 5.0 // Bonus por tener métricas
		}
		if total, ok := popImpact["total_people_affected"].(float64); ok && total > 0 {
			// Si el número es grande, dar más relevancia
			if total > 1000 {
				populationPoints += 10.0
			} else if total > 100 {
				populationPoints += 5.0
			} else {
				populationPoints += 2.0
			}
		}
	}

	score += math.Min(populationPoints, 30.0) // Subir límite a 30 si tiene métricas

	// 4. Contenido extenso (10 puntos)
	if len(article.Text) > 2000 {
		score += 10.0
	}

	return math.Min(score, 100.0)
}

// ========== HELPERS ==========

func getSliceCount(m map[string]interface{}, key string) int {
	if val, ok := m[key]; ok {
		if slice, ok := val.([]interface{}); ok {
			return len(slice)
		}
	}
	return 0
}
