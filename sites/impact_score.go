package sites

import (
	"context"
	"crawler/db"
	"fmt"
	"math"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// CalculateImpactScore calcula el score de impacto de un artículo
func CalculateImpactScore(article SemanticArticle) ImpactScore {
	score := ImpactScore{
		CalculatedAt: time.Now(),
		Version:      "v1.0",
	}

	// 1. Relevancia con UdeA (30%)
	score.UdeARelevance = calculateUdeARelevance(article)

	// 2. Impacto Temático (20%)
	score.ThematicImpact = calculateThematicImpact(article)

	// 3. Sentiment Score (20%)
	score.SentimentScore = calculateSentimentComponent(article)

	// 4. Alcance del Medio (20%)
	score.MediaReach = calculateMediaReach(article)

	// 5. Profundidad del Aporte (10%)
	score.ContributionDepth = calculateContributionDepth(article)

	// Calcular score total (0-100)
	score.TotalScore =
		score.UdeARelevance.Score*score.UdeARelevance.Weight +
			score.ThematicImpact.Score*score.ThematicImpact.Weight +
			score.SentimentScore.Score*score.SentimentScore.Weight +
			score.MediaReach.Score*score.MediaReach.Weight +
			score.ContributionDepth.Score*score.ContributionDepth.Weight

	// Calcular métricas para IIS
	score.MediaExposure = calculateMediaExposure(article, score)
	score.SentimentPolarity = calculateSentimentPolarity(article)
	score.PolicyInfluence = calculatePolicyInfluence(article)
	score.EngagementScore = calculateEngagement(article)

	// Calcular IIS (Integrated Impact Score)
	score.IIS =
		0.35*score.MediaExposure +
			0.25*score.SentimentPolarity +
			0.25*score.PolicyInfluence +
			0.15*score.EngagementScore

	return score
}

// calculateUdeARelevance calcula relevancia con UdeA (30%)
func calculateUdeARelevance(article SemanticArticle) ComponentScore {
	component := ComponentScore{
		Weight:  0.30,
		Factors: []string{},
	}

	score := 0.0
	maxScore := 100.0

	// 1. Link strength base (40 puntos)
	linkScore := article.UdeALink.LinkStrength * 40.0
	score += linkScore
	if linkScore > 0 {
		component.Factors = append(component.Factors,
			fmt.Sprintf("Vínculo UdeA: %.0f/40", linkScore))
	}

	// 2. Mención explícita (30 puntos)
	if article.UdeALink.HasDirectMention {
		score += 30.0
		component.Factors = append(component.Factors, "Mención explícita: +30")
	}

	// 3. Investigadores mencionados (15 puntos)
	if len(article.Researchers) > 0 {
		researcherScore := math.Min(float64(len(article.Researchers))*5.0, 15.0)
		score += researcherScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d investigadores: +%.0f", len(article.Researchers), researcherScore))
	}

	// 4. Grupos de investigación (10 puntos)
	if len(article.ResearchGroups) > 0 {
		groupScore := math.Min(float64(len(article.ResearchGroups))*5.0, 10.0)
		score += groupScore
		component.Factors = append(component.Factors,
			fmt.Sprintf("%d grupos: +%.0f", len(article.ResearchGroups), groupScore))
	}

	// 5. Facultades mencionadas (5 puntos)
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

// calculateThematicImpact calcula impacto temático (20%)
func calculateThematicImpact(article SemanticArticle) ComponentScore {
	component := ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	// Pesos por área temática
	areaWeights := map[string]float64{
		"Salud":                90.0, // Máxima prioridad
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

	// Promedio de las categorías encontradas
	if categoriesFound > 0 {
		score = score / float64(categoriesFound)
	} else {
		score = 30.0 // Score base para artículos sin categoría clara
		component.Factors = append(component.Factors, "Sin categoría específica: 30")
	}

	// Bonus por múltiples áreas (interdisciplinario)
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

// calculateSentimentComponent calcula componente de sentimiento (20%)
func calculateSentimentComponent(article SemanticArticle) ComponentScore {
	component := ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	sentiment := article.SentimentAnalysis
	score := 50.0 // Base neutral

	// Ajustar por sentimiento general
	switch sentiment.OverallSentiment {
	case "positive":
		score = 50.0 + (sentiment.SentimentScore * 50.0)
		component.Factors = append(component.Factors,
			fmt.Sprintf("Sentimiento positivo: %.1f", score))
	case "negative":
		// Noticias negativas aún tienen impacto (visibilidad de problemas)
		score = 50.0 + (math.Abs(sentiment.SentimentScore) * 30.0)
		component.Factors = append(component.Factors,
			fmt.Sprintf("Sentimiento negativo (visibilidad): %.1f", score))
	case "neutral":
		score = 50.0
		component.Factors = append(component.Factors, "Sentimiento neutral: 50")
	}

	// Bonus por crisis (alta relevancia social)
	if sentiment.IsCrisis {
		score += 10.0
		component.Factors = append(component.Factors, "Crisis identificada: +10")
	}

	// Bonus por avance/logro
	if sentiment.IsBreakthrough {
		score += 15.0
		component.Factors = append(component.Factors, "Avance científico: +15")
	}

	// Bonus por requerir acción
	if sentiment.RequiresAction {
		score += 10.0
		component.Factors = append(component.Factors, "Requiere acción: +10")
	}

	// Bonus por impacto en salud positivo
	if sentiment.HealthImpact.Sentiment == "positive" {
		score += 10.0
		component.Factors = append(component.Factors, "Impacto positivo en salud: +10")
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Sentimiento: %.1f/100 - %s con confianza %.0f%%",
		component.Score, sentiment.OverallSentiment, sentiment.Confidence*100)

	return component
}

// calculateMediaReach calcula alcance del medio (20%)
func calculateMediaReach(article SemanticArticle) ComponentScore {
	component := ComponentScore{
		Weight:  0.20,
		Factors: []string{},
	}

	// Ranking de medios por alcance
	mediaScores := map[string]float64{
		"El Tiempo":     90.0, // Mayor circulación nacional
		"El Colombiano": 75.0, // Regional fuerte
		"El Espectador": 85.0,
		"Semana":        80.0,
		"RCN":           85.0,
		"Caracol":       85.0,
	}

	source := article.Source
	score := 50.0 // Score base para medios no listados

	// Buscar coincidencia con medios conocidos
	for media, mediaScore := range mediaScores {
		if strings.Contains(strings.ToLower(source), strings.ToLower(media)) {
			score = mediaScore
			component.Factors = append(component.Factors,
				fmt.Sprintf("Medio: %s (%.0f)", media, mediaScore))
			break
		}
	}

	// Si no se encontró, es un medio regional/local
	if score == 50.0 {
		component.Factors = append(component.Factors,
			fmt.Sprintf("Medio regional: %s (50)", source))
	}

	component.Score = score
	component.Explanation = fmt.Sprintf("Alcance mediático: %.1f/100 basado en la relevancia del medio", component.Score)

	return component
}

// calculateContributionDepth calcula profundidad del aporte (10%)
func calculateContributionDepth(article SemanticArticle) ComponentScore {
	component := ComponentScore{
		Weight:  0.10,
		Factors: []string{},
	}

	score := 0.0

	// 1. Información de investigación presente (40 puntos)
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

	// 2. Entidades identificadas (30 puntos)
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

	// 3. Producción científica mencionada (15 puntos)
	if article.UdeALink.HasScientificOutput {
		score += 15.0
		component.Factors = append(component.Factors, "Producción científica: +15")
	}

	// 4. Impacto social definido (15 puntos)
	if research.SocialImpact != "" {
		score += 15.0
		component.Factors = append(component.Factors, "Impacto social descrito: +15")
	}

	component.Score = math.Min(score, 100.0)
	component.Explanation = fmt.Sprintf("Profundidad: %.1f/100 basado en nivel de detalle y análisis", component.Score)

	return component
}

// calculateMediaExposure calcula exposición mediática para IIS
func calculateMediaExposure(article SemanticArticle, score ImpactScore) float64 {
	// Combina alcance del medio + relevancia UdeA
	exposure := (score.MediaReach.Score * 0.6) + (score.UdeARelevance.Score * 0.4)
	return math.Min(exposure, 100.0)
}

// calculateSentimentPolarity calcula polaridad de sentimiento para IIS
func calculateSentimentPolarity(article SemanticArticle) float64 {
	sentiment := article.SentimentAnalysis

	// Convertir sentimiento a escala 0-100
	// Positivo = 70-100, Neutral = 40-60, Negativo = 0-30
	switch sentiment.OverallSentiment {
	case "positive":
		return 70.0 + (sentiment.SentimentScore * 30.0)
	case "neutral":
		return 50.0
	case "negative":
		// Noticias negativas tienen valor informativo
		return 30.0 + (math.Abs(sentiment.SentimentScore) * 20.0)
	default:
		return 50.0
	}
}

// calculatePolicyInfluence calcula influencia en política pública para IIS
func calculatePolicyInfluence(article SemanticArticle) float64 {
	score := 0.0

	// 1. Requiere acción política (30 puntos)
	if article.SentimentAnalysis.RequiresAction {
		score += 30.0
	}

	// 2. Categoría de política pública (25 puntos)
	for _, cat := range article.Categories {
		if cat == "Política pública" {
			score += 25.0
			break
		}
	}

	// 3. Organizaciones gubernamentales mencionadas (20 puntos)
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

	// 4. Impacto social significativo (25 puntos)
	if article.SentimentAnalysis.SocialImpact.Sentiment == "positive" ||
		article.SentimentAnalysis.SocialImpact.Sentiment == "negative" {
		score += 25.0
	}

	return math.Min(score, 100.0)
}

// calculateEngagement calcula engagement para IIS
func calculateEngagement(article SemanticArticle) float64 {
	score := 0.0

	// 1. Crisis genera engagement (30 puntos)
	if article.SentimentAnalysis.IsCrisis {
		score += 30.0
	}

	// 2. Avance científico genera engagement (25 puntos)
	if article.SentimentAnalysis.IsBreakthrough {
		score += 25.0
	}

	// 3. Múltiples emociones = mayor engagement (20 puntos)
	emotionCount := len(article.SentimentAnalysis.Emotions)
	if emotionCount > 0 {
		emotionScore := math.Min(float64(emotionCount)*7.0, 20.0)
		score += emotionScore
	}

	// 4. Poblaciones afectadas (15 puntos)
	if len(article.Populations) > 0 {
		popScore := math.Min(float64(len(article.Populations))*5.0, 15.0)
		score += popScore
	}

	// 5. Contenido profundo (10 puntos)
	if len(article.Text) > 2000 {
		score += 10.0
	}

	return math.Min(score, 100.0)
}

// GetTopImpactArticles obtiene artículos ordenados por impacto
func GetTopImpactArticles(limit int, scoreType string) ([]SemanticArticle, error) {
	collection := db.GetCollection("semantic_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sortField := "impact_score.total_score"
	if scoreType == "iis" {
		sortField = "impact_score.iis"
	}

	opts := options.Find().
		SetSort(bson.D{{Key: sortField, Value: -1}}).
		SetLimit(int64(limit))

	cursor, err := collection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []SemanticArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	// Ensure returned articles include a computed ImpactScore. If missing, calculate and persist it.
	for i, art := range articles {
		if art.ImpactScore.CalculatedAt.IsZero() {
			impact := CalculateImpactScore(art)
			articles[i].ImpactScore = impact

			// Persist the calculated impact score back to MongoDB so future queries return it
			_, err := collection.UpdateOne(ctx, bson.M{"content_hash": art.ContentHash}, bson.M{"$set": bson.M{"impact_score": impact}})
			if err != nil {
				// Log and continue; don't fail the whole request because of a single update error
				fmt.Printf("Warning: no se pudo persistir impact_score para %s: %v\n", art.ContentHash, err)
			}
		}
	}

	return articles, nil
}

// GetImpactStats obtiene estadísticas de impacto
func GetImpactStats() (map[string]interface{}, error) {
	collection := db.GetCollection("semantic_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Pipeline de agregación para estadísticas
	pipeline := []bson.M{
		{
			"$group": bson.M{
				"_id":             nil,
				"avg_total_score": bson.M{"$avg": "$impact_score.total_score"},
				"max_total_score": bson.M{"$max": "$impact_score.total_score"},
				"min_total_score": bson.M{"$min": "$impact_score.total_score"},
				"avg_iis":         bson.M{"$avg": "$impact_score.iis"},
				"max_iis":         bson.M{"$max": "$impact_score.iis"},
				"min_iis":         bson.M{"$min": "$impact_score.iis"},
				"count":           bson.M{"$sum": 1},
			},
		},
	}

	cursor, err := collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var results []bson.M
	if err := cursor.All(ctx, &results); err != nil {
		return nil, err
	}

	if len(results) == 0 {
		return map[string]interface{}{
			"message": "No hay artículos procesados",
		}, nil
	}

	stats := results[0]
	delete(stats, "_id")

	// Distribución por rangos de score
	ranges := map[string]int64{
		"muy_alto": 0, // 80-100
		"alto":     0, // 60-80
		"medio":    0, // 40-60
		"bajo":     0, // 20-40
		"muy_bajo": 0, // 0-20
	}

	// Contar por rangos
	for _, rangeKey := range []string{"muy_alto", "alto", "medio", "bajo", "muy_bajo"} {
		var min, max float64
		switch rangeKey {
		case "muy_alto":
			min, max = 80.0, 100.0
		case "alto":
			min, max = 60.0, 80.0
		case "medio":
			min, max = 40.0, 60.0
		case "bajo":
			min, max = 20.0, 40.0
		case "muy_bajo":
			min, max = 0.0, 20.0
		}

		count, _ := collection.CountDocuments(ctx, bson.M{
			"impact_score.total_score": bson.M{
				"$gte": min,
				"$lt":  max,
			},
		})
		ranges[rangeKey] = count
	}

	stats["distribution"] = ranges

	return stats, nil
}
