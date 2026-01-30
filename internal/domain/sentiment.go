package domain

import "time"

// SentimentAnalysis representa el análisis de sentimiento
type SentimentAnalysis struct {
	OverallSentiment string  `bson:"overall_sentiment" json:"overall_sentiment"`
	SentimentScore   float64 `bson:"sentiment_score" json:"sentiment_score"`
	Confidence       float64 `bson:"confidence" json:"confidence"`

	HealthImpact   ImpactSentiment `bson:"health_impact" json:"health_impact"`
	SocialImpact   ImpactSentiment `bson:"social_impact" json:"social_impact"`
	EconomicImpact ImpactSentiment `bson:"economic_impact" json:"economic_impact"`

	PositiveAspects []string `bson:"positive_aspects" json:"positive_aspects"`
	NegativeAspects []string `bson:"negative_aspects" json:"negative_aspects"`
	NeutralAspects  []string `bson:"neutral_aspects" json:"neutral_aspects"`
	Emotions        []string `bson:"emotions" json:"emotions"`

	PositiveKeywords []string `bson:"positive_keywords" json:"positive_keywords"`
	NegativeKeywords []string `bson:"negative_keywords" json:"negative_keywords"`

	IsCrisis        bool   `bson:"is_crisis" json:"is_crisis"`
	IsBreakthrough  bool   `bson:"is_breakthrough" json:"is_breakthrough"`
	RequiresAction  bool   `bson:"requires_action" json:"requires_action"`
	ToneDescription string `bson:"tone_description" json:"tone_description"`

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
