package sentiment

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"crawler/pkg/ai"
	"fmt"
	"strings"
	"time"
)

// SentimentService maneja el análisis de sentimiento
type SentimentService struct {
	semanticRepo    repository.SemanticArticleRepository
	sentimentRepo   repository.SentimentAnalysisRepository
	sentimentClient *ai.SentimentClient
	logger          Logger
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// AnalyzeResult contiene el resultado del análisis
type AnalyzeResult struct {
	TotalProcessed int
	TotalAnalyzed  int
	Errors         []error
	Duration       time.Duration
}

// NewSentimentService crea una nueva instancia del servicio de sentimiento
func NewSentimentService(
	semanticRepo repository.SemanticArticleRepository,
	sentimentRepo repository.SentimentAnalysisRepository,
	sentimentClient *ai.SentimentClient,
	logger Logger,
) *SentimentService {
	return &SentimentService{
		semanticRepo:    semanticRepo,
		sentimentRepo:   sentimentRepo,
		sentimentClient: sentimentClient,
		logger:          logger,
	}
}

// AnalyzeSentiment analiza el sentimiento de un artículo semántico
func (s *SentimentService) AnalyzeSentiment(
	ctx context.Context,
	semanticArticle *domain.SemanticArticle,
) (*domain.SentimentAnalysis, error) {
	if semanticArticle == nil {
		return nil, fmt.Errorf("artículo semántico no puede ser nil")
	}

	// 1. Sentimiento desde Python (RoBERTuito)
	sentimentResult, err := s.sentimentClient.AnalyzeSentiment(
		ctx,
		semanticArticle.Title,
		semanticArticle.Text,
	)
	if err != nil {
		s.logger.Error("Error llamando servicio Python de sentimiento", err, "url", semanticArticle.URL)
		// Fallback a análisis por reglas si Python falla
		s.logger.Info("Usando análisis por reglas como fallback", "url", semanticArticle.URL)
		fullText := strings.ToLower(semanticArticle.Title + " " + semanticArticle.Text)
		analysis := s.analyzeByRules(fullText, semanticArticle.Title)
		analysis.Source = semanticArticle.Source
		analysis.ComputedAt = time.Now()
		return &analysis, nil
	}

	// 2. Crear análisis con resultados de Python
	analysis := domain.SentimentAnalysis{
		OverallSentiment: sentimentResult.OverallSentiment,
		SentimentScore:   sentimentResult.SentimentScore,
		Confidence:       sentimentResult.Confidence,
		Source:           semanticArticle.Source,
		ComputedAt:       time.Now(),
	}

	// 3. Análisis de impactos (calculado en Go)
	fullText := strings.ToLower(semanticArticle.Title + " " + semanticArticle.Text)
	analysis.HealthImpact = s.analyzeHealthImpact(fullText)
	analysis.SocialImpact = s.analyzeSocialImpact(fullText)
	analysis.EconomicImpact = s.analyzeEconomicImpact(fullText)

	return &analysis, nil
}

// AnalyzeAllSentiments procesa todos los artículos semánticos
func (s *SentimentService) AnalyzeAllSentiments(ctx context.Context) (*AnalyzeResult, error) {
	return s.AnalyzeBySource(ctx, "")
}

// AnalyzeBySource procesa artículos semánticos de un periódico específico
// Si source está vacío, procesa todos los artículos
func (s *SentimentService) AnalyzeBySource(ctx context.Context, source string) (*AnalyzeResult, error) {
	startTime := time.Now()
	result := &AnalyzeResult{
		Errors: []error{},
	}

	// Obtener artículos semánticos filtrados por source
	articles, err := s.semanticRepo.FindBySource(ctx, source, 10000)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo artículos semánticos: %w", err)
	}

	if source != "" {
		s.logger.Info("Iniciando análisis de sentimiento", "source", source, "total", len(articles))
	} else {
		s.logger.Info("Iniciando análisis de sentimiento", "total", len(articles))
	}

	for _, article := range articles {
		result.TotalProcessed++

		// Verificar si ya tiene análisis de sentimiento
		existing, err := s.sentimentRepo.FindByHash(ctx, article.ContentHash)
		if err != nil {
			s.logger.Error("Error verificando análisis existente", err, "hash", article.ContentHash)
			result.Errors = append(result.Errors, fmt.Errorf("error verificando %s: %w", article.URL, err))
			continue
		}

		if existing == nil || existing.SentimentAnalysis.ComputedAt.IsZero() {
			// Analizar sentimiento
			sentiment, err := s.AnalyzeSentiment(ctx, article)
			if err != nil {
				s.logger.Error("Error analizando sentimiento", err, "url", article.URL)
				result.Errors = append(result.Errors, fmt.Errorf("error en %s: %w", article.URL, err))
				continue
			}

			// Crear documento de análisis de sentimiento
			sentimentDoc := &domain.SentimentAnalysisDocument{
				ContentHash:       article.ContentHash,
				SentimentAnalysis: *sentiment,
			}

			// Guardar en colección separada
			if err := s.sentimentRepo.Save(ctx, sentimentDoc); err != nil {
				s.logger.Error("Error guardando análisis de sentimiento", err, "url", article.URL)
				result.Errors = append(result.Errors, fmt.Errorf("error guardando %s: %w", article.URL, err))
				continue
			}

			result.TotalAnalyzed++
		} else {
			s.logger.Debug("Artículo ya analizado", "hash", article.ContentHash)
		}

		if result.TotalAnalyzed%10 == 0 {
			s.logger.Info("Progreso de análisis de sentimiento",
				"processed", result.TotalProcessed,
				"analyzed", result.TotalAnalyzed)
		}
	}

	result.Duration = time.Since(startTime)
	return result, nil
}

// analyzeByRules análisis basado en palabras clave (fallback si Python falla)
func (s *SentimentService) analyzeByRules(text, title string) domain.SentimentAnalysis {
	analysis := domain.SentimentAnalysis{}

	positiveWords := map[string]float64{
		"avance": 0.8, "logro": 0.8, "éxito": 0.9, "mejora": 0.7,
		"beneficio": 0.7, "solución": 0.8, "innovación": 0.7,
		"desarrollo": 0.6, "progreso": 0.7,
	}

	negativeWords := map[string]float64{
		"crisis": -0.9, "problema": -0.6, "preocupación": -0.7,
		"riesgo": -0.7, "amenaza": -0.8, "muerte": -0.9,
		"enfermedad": -0.6, "contagio": -0.7,
	}

	positiveScore := 0.0
	negativeScore := 0.0
	positiveCount := 0
	negativeCount := 0

	for word, weight := range positiveWords {
		if strings.Contains(text, word) {
			positiveScore += weight
			positiveCount++
		}
	}

	for word, weight := range negativeWords {
		if strings.Contains(text, word) {
			negativeScore += weight
			negativeCount++
		}
	}

	totalScore := positiveScore + negativeScore
	totalCount := positiveCount + negativeCount

	if totalCount > 0 {
		analysis.SentimentScore = totalScore / float64(totalCount)
	}

	if analysis.SentimentScore > 0.2 {
		analysis.OverallSentiment = "positive"
		analysis.Confidence = 0.5 // Menor confianza para fallback
	} else if analysis.SentimentScore < -0.2 {
		analysis.OverallSentiment = "negative"
		analysis.Confidence = 0.5
	} else {
		analysis.OverallSentiment = "neutral"
		analysis.Confidence = 0.5
	}

	analysis.HealthImpact = s.analyzeHealthImpact(text)
	analysis.SocialImpact = s.analyzeSocialImpact(text)
	analysis.EconomicImpact = s.analyzeEconomicImpact(text)

	return analysis
}

func (s *SentimentService) analyzeHealthImpact(text string) domain.ImpactSentiment {
	impact := domain.ImpactSentiment{
		Indicators: []string{},
	}

	healthPositive := []string{
		"mejora en salud", "reducción de enfermedades", "prevención",
		"tratamiento efectivo", "cura", "vacuna", "recuperación",
		"salud pública mejorada",
	}

	healthNegative := []string{
		"crisis sanitaria", "brote", "epidemia", "contagio",
		"mortalidad", "morbilidad", "enfermedad grave",
		"deterioro de salud", "riesgo para la salud",
	}

	positiveCount := 0
	negativeCount := 0

	for _, keyword := range healthPositive {
		if strings.Contains(text, keyword) {
			positiveCount++
			impact.Indicators = append(impact.Indicators, keyword)
		}
	}

	for _, keyword := range healthNegative {
		if strings.Contains(text, keyword) {
			negativeCount++
			impact.Indicators = append(impact.Indicators, keyword)
		}
	}

	if positiveCount > negativeCount {
		impact.Sentiment = "positive"
		impact.Score = 0.7
		impact.Description = "El artículo presenta avances o mejoras en salud"
	} else if negativeCount > positiveCount {
		impact.Sentiment = "negative"
		impact.Score = -0.7
		impact.Description = "El artículo presenta preocupaciones o problemas de salud"
	} else if positiveCount > 0 && negativeCount > 0 {
		impact.Sentiment = "mixed"
		impact.Score = 0.0
		impact.Description = "El artículo presenta tanto aspectos positivos como negativos en salud"
	} else {
		impact.Sentiment = "neutral"
		impact.Score = 0.0
		impact.Description = "No hay mención significativa de impacto en salud"
	}

	return impact
}

func (s *SentimentService) analyzeSocialImpact(text string) domain.ImpactSentiment {
	impact := domain.ImpactSentiment{
		Indicators: []string{},
	}

	socialPositive := []string{
		"inclusión", "equidad", "justicia social", "bienestar social",
		"desarrollo comunitario", "empoderamiento", "participación ciudadana",
		"reducción de desigualdad",
	}

	socialNegative := []string{
		"desigualdad", "exclusión", "marginación", "vulnerabilidad social",
		"pobreza", "discriminación", "violencia", "crisis social",
	}

	positiveCount := 0
	negativeCount := 0

	for _, keyword := range socialPositive {
		if strings.Contains(text, keyword) {
			positiveCount++
			impact.Indicators = append(impact.Indicators, keyword)
		}
	}

	for _, keyword := range socialNegative {
		if strings.Contains(text, keyword) {
			negativeCount++
			impact.Indicators = append(impact.Indicators, keyword)
		}
	}

	if positiveCount > negativeCount {
		impact.Sentiment = "positive"
		impact.Score = 0.7
		impact.Description = "El artículo presenta mejoras o beneficios sociales"
	} else if negativeCount > positiveCount {
		impact.Sentiment = "negative"
		impact.Score = -0.7
		impact.Description = "El artículo presenta problemas o preocupaciones sociales"
	} else if positiveCount > 0 && negativeCount > 0 {
		impact.Sentiment = "mixed"
		impact.Score = 0.0
		impact.Description = "El artículo presenta tanto aspectos positivos como negativos sociales"
	} else {
		impact.Sentiment = "neutral"
		impact.Score = 0.0
		impact.Description = "No hay mención significativa de impacto social"
	}

	return impact
}

func (s *SentimentService) analyzeEconomicImpact(text string) domain.ImpactSentiment {
	impact := domain.ImpactSentiment{
		Indicators: []string{},
	}

	economicPositive := []string{
		"crecimiento económico", "desarrollo económico", "inversión",
		"financiamiento", "recursos", "presupuesto", "beneficio económico",
		"empleo", "oportunidades",
	}

	economicNegative := []string{
		"crisis económica", "falta de recursos", "recorte presupuestario",
		"desempleo", "pobreza económica", "costo elevado",
	}

	positiveCount := 0
	negativeCount := 0

	for _, keyword := range economicPositive {
		if strings.Contains(text, keyword) {
			positiveCount++
			impact.Indicators = append(impact.Indicators, keyword)
		}
	}

	for _, keyword := range economicNegative {
		if strings.Contains(text, keyword) {
			negativeCount++
			impact.Indicators = append(impact.Indicators, keyword)
		}
	}

	if positiveCount > negativeCount {
		impact.Sentiment = "positive"
		impact.Score = 0.6
		impact.Description = "El artículo menciona beneficios o desarrollo económico"
	} else if negativeCount > positiveCount {
		impact.Sentiment = "negative"
		impact.Score = -0.6
		impact.Description = "El artículo menciona problemas o limitaciones económicas"
	} else if positiveCount > 0 && negativeCount > 0 {
		impact.Sentiment = "mixed"
		impact.Score = 0.0
		impact.Description = "El artículo presenta aspectos económicos mixtos"
	} else {
		impact.Sentiment = "neutral"
		impact.Score = 0.0
		impact.Description = "No hay mención significativa de impacto económico"
	}

	return impact
}
