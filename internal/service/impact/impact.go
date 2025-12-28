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
	semanticRepo repository.SemanticArticleRepository
	logger       Logger
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// CalculateResult contiene el resultado del cálculo
type CalculateResult struct {
	TotalProcessed int
	TotalCalculated int
	Errors         []error
	Duration       time.Duration
}

// NewImpactService crea una nueva instancia del servicio de impact
func NewImpactService(
	semanticRepo repository.SemanticArticleRepository,
	logger Logger,
) *ImpactService {
	return &ImpactService{
		semanticRepo: semanticRepo,
		logger:       logger,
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

	score := domain.ImpactScore{
		CalculatedAt: time.Now(),
		Version:      "v1.0",
	}

	// 1. Relevancia con UdeA (30%)
	score.UdeARelevance = s.calculateUdeARelevance(semanticArticle)

	// 2. Impacto Temático (20%)
	score.ThematicImpact = s.calculateThematicImpact(semanticArticle)

	// 3. Sentiment Score (20%)
	score.SentimentScore = s.calculateSentimentComponent(semanticArticle)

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
	score.MediaExposure = s.calculateMediaExposure(semanticArticle, score)
	score.SentimentPolarity = s.calculateSentimentPolarity(semanticArticle)
	score.PolicyInfluence = s.calculatePolicyInfluence(semanticArticle)
	score.EngagementScore = s.calculateEngagement(semanticArticle)

	// Calcular IIS (Integrated Impact Score)
	score.IIS =
		0.35*score.MediaExposure +
			0.25*score.SentimentPolarity +
			0.25*score.PolicyInfluence +
			0.15*score.EngagementScore

	return &score, nil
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

	if len(article.Researchers) > 0 {
		researcherScore := math.Min(float64(len(article.Researchers))*5.0, 15.0)
		score += researcherScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d investigadores: +%.0f", len(article.Researchers), researcherScore))
	}

	if len(article.ResearchGroups) > 0 {
		groupScore := math.Min(float64(len(article.ResearchGroups))*5.0, 10.0)
		score += groupScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d grupos: +%.0f", len(article.ResearchGroups), groupScore))
	}

	if len(article.Faculties) > 0 {
		facultyScore := math.Min(float64(len(article.Faculties))*2.0, 5.0)
		score += facultyScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d facultades: +%.0f", len(article.Faculties), facultyScore))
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

	for _, category := range article.Categories {
		if weight, exists := areaWeights[category]; exists {
			score += weight
			categoriesFound++
			component.Factors = append(component.Factors,
				fmt.Sprintf("%s: %.0f", category, weight))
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

func (s *ImpactService) calculateSentimentComponent(article *domain.SemanticArticle) domain.ComponentScore {
	component := domain.ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	sentiment := article.SentimentAnalysis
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

	research := article.ResearchInfo
	if research.StudyDescription != "" {
		score += 15.0
		component.Factors = append(component.Factors, "Descripción de estudio: +15")
	}
	if len(research.Findings) > 0 {
		findingScore := math.Min(float64(len(research.Findings))*5.0, 15.0)
		score += findingScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d hallazgos: +%.0f", len(research.Findings), findingScore))
	}
	if research.ResearchSummary != "" {
		score += 10.0
		component.Factors = append(component.Factors, "Resumen de investigación: +10")
	}

	totalEntities := len(article.Researchers) +
		len(article.ResearchGroups) +
		len(article.Organizations) +
		len(article.Populations)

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

	if research.SocialImpact != "" {
		score += 15.0
		component.Factors = append(component.Factors, "Impacto social descrito: +15")
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Profundidad: %.1f/100 basado en nivel de detalle y análisis", component.Score)

	return component
}

func (s *ImpactService) calculateMediaExposure(article *domain.SemanticArticle, score domain.ImpactScore) float64 {
	exposure := (score.MediaReach.Score * 0.6) + (score.UdeARelevance.Score * 0.4)
	return math.Min(exposure, 100.0)
}

func (s *ImpactService) calculateSentimentPolarity(article *domain.SemanticArticle) float64 {
	sentiment := article.SentimentAnalysis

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

func (s *ImpactService) calculatePolicyInfluence(article *domain.SemanticArticle) float64 {
	score := 0.0

	if article.SentimentAnalysis.RequiresAction {
		score += 30.0
	}

	for _, cat := range article.Categories {
		if cat == "Política pública" {
			score += 25.0
			break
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

	if article.SentimentAnalysis.SocialImpact.Sentiment == "positive" ||
		article.SentimentAnalysis.SocialImpact.Sentiment == "negative" {
		score += 25.0
	}

	return math.Min(score, 100.0)
}

func (s *ImpactService) calculateEngagement(article *domain.SemanticArticle) float64 {
	score := 0.0

	if article.SentimentAnalysis.IsCrisis {
		score += 30.0
	}

	if article.SentimentAnalysis.IsBreakthrough {
		score += 25.0
	}

	emotionCount := len(article.SentimentAnalysis.Emotions)
	if emotionCount > 0 {
		emotionScore := math.Min(float64(emotionCount)*7.0, 20.0)
		score += emotionScore
	}

	if len(article.Populations) > 0 {
		popScore := math.Min(float64(len(article.Populations))*5.0, 15.0)
		score += popScore
	}

	if len(article.Text) > 2000 {
		score += 10.0
	}

	return math.Min(score, 100.0)
}

