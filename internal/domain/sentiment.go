package domain

import "time"

// SentimentAnalysis representa el análisis de sentimiento simplificado
type SentimentAnalysis struct {
	// ===== CAMPOS PRINCIPALES (desde Python/RoBERTuito) =====
	OverallSentiment string  `bson:"overall_sentiment" json:"overall_sentiment"`
	SentimentScore   float64 `bson:"sentiment_score" json:"sentiment_score"`
	Confidence       float64 `bson:"confidence" json:"confidence"`

	// ===== IMPACTOS (calculados en Go) =====
	HealthImpact   ImpactSentiment `bson:"health_impact" json:"health_impact"`
	SocialImpact   ImpactSentiment `bson:"social_impact" json:"social_impact"`
	EconomicImpact ImpactSentiment `bson:"economic_impact" json:"economic_impact"`

	// ===== METADATA =====
	Source     string    `bson:"source" json:"source"`
	ComputedAt time.Time `bson:"computed_at" json:"computed_at"`
}

// ImpactSentiment representa el sentimiento de un impacto específico
type ImpactSentiment struct {
	Sentiment   string   `bson:"sentiment" json:"sentiment"`
	Score       float64  `bson:"score" json:"score"`
	Indicators  []string `bson:"indicators" json:"indicators"`
	Description string   `bson:"description" json:"description"`
}
