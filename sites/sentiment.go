package sites

import (
	"context"
	"crawler/db"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// AnalyzeSentiment analiza el sentimiento de un artículo
func AnalyzeSentiment(article CleanedArticle) (SentimentAnalysis, error) {
	fullText := strings.ToLower(article.Title + " " + article.Text)

	// 1. Análisis basado en reglas (rápido, no usa API)
	ruleBased := analyzeByRules(fullText, article.Title)

	// 2. Análisis con Gemini AI (más preciso, usa 1 request)
	aiAnalysis, err := analyzeWithGemini(article.Title, article.Text)
	if err != nil {
		fmt.Printf("  ⚠️  Error en análisis AI, usando solo reglas: %v\n", err)
		// Si falla AI, usar solo análisis por reglas
		return ruleBased, nil
	}

	// 3. Combinar ambos análisis
	combined := combineAnalyses(ruleBased, aiAnalysis)

	// Marcar la fuente y la hora de cómputo. Actualmente Gemini no está
	// implementado (analyzeWithGemini retorna error), así que usamos "rules".
	combined.Source = "rules"
	combined.ComputedAt = time.Now()

	return combined, nil
}

// analyzeByRules análisis basado en palabras clave (no usa API)
func analyzeByRules(text, title string) SentimentAnalysis {
	analysis := SentimentAnalysis{
		PositiveKeywords: []string{},
		NegativeKeywords: []string{},
		PositiveAspects:  []string{},
		NegativeAspects:  []string{},
		NeutralAspects:   []string{},
		Emotions:         []string{},
	}

	// Diccionarios de palabras clave
	positiveWords := map[string]float64{
		"avance":           0.8,
		"logro":            0.8,
		"éxito":            0.9,
		"mejora":           0.7,
		"beneficio":        0.7,
		"solución":         0.8,
		"innovación":       0.7,
		"desarrollo":       0.6,
		"progreso":         0.7,
		"esperanza":        0.7,
		"optimismo":        0.7,
		"reducción":        0.6,
		"prevención":       0.7,
		"cura":             0.9,
		"tratamiento":      0.6,
		"recuperación":     0.8,
		"bienestar":        0.8,
		"calidad de vida":  0.8,
		"impacto positivo": 0.9,
		"contribución":     0.6,
		"aporte":           0.6,
	}

	negativeWords := map[string]float64{
		"crisis":           -0.9,
		"problema":         -0.6,
		"preocupación":     -0.7,
		"riesgo":           -0.7,
		"amenaza":          -0.8,
		"muerte":           -0.9,
		"enfermedad":       -0.6,
		"contagio":         -0.7,
		"brote":            -0.8,
		"epidemia":         -0.9,
		"pandemia":         -0.9,
		"vulnerabilidad":   -0.7,
		"desigualdad":      -0.7,
		"pobreza":          -0.8,
		"violencia":        -0.9,
		"daño":             -0.7,
		"impacto negativo": -0.9,
		"deterioro":        -0.8,
		"emergencia":       -0.8,
		"alerta":           -0.7,
		"grave":            -0.7,
		"urgente":          -0.6,
		"falleció":         -0.9,
		"víctima":          -0.8,
	}

	// Contextos especiales
	crisisKeywords := []string{
		"crisis", "emergencia", "urgente", "alerta", "brote", "epidemia",
	}

	breakthroughKeywords := []string{
		"descubrimiento", "avance", "innovación", "primero", "pionero",
		"revolucionario", "histórico",
	}

	actionKeywords := []string{
		"urgente", "necesario", "debe", "requiere", "llamado",
		"acción inmediata", "intervención",
	}

	// Emociones
	emotionKeywords := map[string][]string{
		"esperanza":     {"esperanza", "optimismo", "promesa", "futuro prometedor"},
		"preocupación":  {"preocupación", "inquietud", "temor", "preocupante"},
		"urgencia":      {"urgente", "emergencia", "inmediato", "prioritario"},
		"solidaridad":   {"apoyo", "solidaridad", "colaboración", "unión"},
		"incertidumbre": {"incertidumbre", "dudas", "desconocido", "indefinido"},
	}

	// Calcular scores
	positiveScore := 0.0
	negativeScore := 0.0
	positiveCount := 0
	negativeCount := 0

	for word, weight := range positiveWords {
		if strings.Contains(text, word) {
			positiveScore += weight
			positiveCount++
			analysis.PositiveKeywords = append(analysis.PositiveKeywords, word)
		}
	}

	for word, weight := range negativeWords {
		if strings.Contains(text, word) {
			negativeScore += weight
			negativeCount++
			analysis.NegativeKeywords = append(analysis.NegativeKeywords, word)
		}
	}

	// Detectar contextos especiales
	for _, keyword := range crisisKeywords {
		if strings.Contains(text, keyword) {
			analysis.IsCrisis = true
			break
		}
	}

	for _, keyword := range breakthroughKeywords {
		if strings.Contains(text, keyword) {
			analysis.IsBreakthrough = true
			break
		}
	}

	for _, keyword := range actionKeywords {
		if strings.Contains(text, keyword) {
			analysis.RequiresAction = true
			break
		}
	}

	// Detectar emociones
	for emotion, keywords := range emotionKeywords {
		for _, keyword := range keywords {
			if strings.Contains(text, keyword) {
				if !contains(analysis.Emotions, emotion) {
					analysis.Emotions = append(analysis.Emotions, emotion)
				}
				break
			}
		}
	}

	// Calcular sentimiento general
	totalScore := positiveScore + negativeScore
	totalCount := positiveCount + negativeCount

	if totalCount > 0 {
		analysis.SentimentScore = totalScore / float64(totalCount)
	}

	// Determinar sentimiento general
	if analysis.SentimentScore > 0.2 {
		analysis.OverallSentiment = "positive"
		analysis.Confidence = minFloat(0.7, float64(positiveCount)/10.0)
	} else if analysis.SentimentScore < -0.2 {
		analysis.OverallSentiment = "negative"
		analysis.Confidence = minFloat(0.7, float64(negativeCount)/10.0)
	} else {
		analysis.OverallSentiment = "neutral"
		analysis.Confidence = 0.5
	}

	// Analizar impactos específicos
	analysis.HealthImpact = analyzeHealthImpact(text)
	analysis.SocialImpact = analyzeSocialImpact(text)
	analysis.EconomicImpact = analyzeEconomicImpact(text)

	return analysis
}

// analyzeWithGemini análisis de sentimiento con Gemini AI
func analyzeWithGemini(title, text string) (SentimentAnalysis, error) {
	// Por ahora retornamos error para usar solo análisis por reglas
	// Puedes implementar esto después si quieres usar Gemini
	return SentimentAnalysis{}, fmt.Errorf("análisis con Gemini no implementado")
}

// analyzeHealthImpact analiza el impacto en salud
func analyzeHealthImpact(text string) ImpactSentiment {
	impact := ImpactSentiment{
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

// analyzeSocialImpact analiza el impacto social
func analyzeSocialImpact(text string) ImpactSentiment {
	impact := ImpactSentiment{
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

// analyzeEconomicImpact analiza el impacto económico
func analyzeEconomicImpact(text string) ImpactSentiment {
	impact := ImpactSentiment{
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

// combineAnalyses combina análisis por reglas y AI
func combineAnalyses(ruleBased, aiAnalysis SentimentAnalysis) SentimentAnalysis {
	// Por ahora, retornar el basado en reglas
	return ruleBased
}

// GetArticlesBySentiment obtiene artículos filtrados por sentimiento
func GetArticlesBySentiment(sentiment string) ([]SemanticArticle, error) {
	collection := db.GetCollection("semantic_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{"sentiment_analysis.overall_sentiment": sentiment}

	cursor, err := collection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []SemanticArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

// GetSentimentStats obtiene estadísticas de sentimiento
func GetSentimentStats() (map[string]interface{}, error) {
	collection := db.GetCollection("semantic_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Contar por sentimiento
	positive, _ := collection.CountDocuments(ctx, bson.M{"sentiment_analysis.overall_sentiment": "positive"})
	negative, _ := collection.CountDocuments(ctx, bson.M{"sentiment_analysis.overall_sentiment": "negative"})
	neutral, _ := collection.CountDocuments(ctx, bson.M{"sentiment_analysis.overall_sentiment": "neutral"})

	// Crisis y avances
	crisis, _ := collection.CountDocuments(ctx, bson.M{"sentiment_analysis.is_crisis": true})
	breakthroughs, _ := collection.CountDocuments(ctx, bson.M{"sentiment_analysis.is_breakthrough": true})
	actionRequired, _ := collection.CountDocuments(ctx, bson.M{"sentiment_analysis.requires_action": true})

	total := positive + negative + neutral

	var positivePercentage, negativePercentage, neutralPercentage float64
	if total > 0 {
		positivePercentage = float64(positive) / float64(total) * 100
		negativePercentage = float64(negative) / float64(total) * 100
		neutralPercentage = float64(neutral) / float64(total) * 100
	}

	stats := map[string]interface{}{
		"total": total,
		"by_sentiment": map[string]interface{}{
			"positive":            positive,
			"negative":            negative,
			"neutral":             neutral,
			"positive_percentage": positivePercentage,
			"negative_percentage": negativePercentage,
			"neutral_percentage":  neutralPercentage,
		},
		"special_categories": map[string]int64{
			"crisis":          crisis,
			"breakthroughs":   breakthroughs,
			"action_required": actionRequired,
		},
	}

	return stats, nil
}

// Helper functions
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
