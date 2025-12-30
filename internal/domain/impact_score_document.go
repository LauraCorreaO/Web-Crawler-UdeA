package domain

import "time"

// ImpactScoreDocument representa un impact score en su propia colección
type ImpactScoreDocument struct {
	ID          string      `bson:"_id,omitempty" json:"id"`
	ContentHash string      `bson:"content_hash" json:"content_hash"` // FK a semantic_articles
	ImpactScore ImpactScore `bson:",inline"`                          // Inline todos los campos
	CreatedAt   time.Time   `bson:"created_at" json:"created_at"`
	UpdatedAt   time.Time   `bson:"updated_at" json:"updated_at"`
}
