package domain

import "time"

// SentimentAnalysisDocument representa un análisis de sentimiento en su propia colección
type SentimentAnalysisDocument struct {
	ID                string            `bson:"_id,omitempty" json:"id"`
	ContentHash       string            `bson:"content_hash" json:"content_hash"` // FK a semantic_articles
	SentimentAnalysis SentimentAnalysis `bson:",inline"`                          // Inline todos los campos
	CreatedAt         time.Time         `bson:"created_at" json:"created_at"`
	UpdatedAt         time.Time         `bson:"updated_at" json:"updated_at"`
}
