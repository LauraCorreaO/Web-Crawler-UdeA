package domain

import "time"

// CleanedArticle representa un artículo después del proceso de limpieza
type CleanedArticle struct {
	ID             string    `bson:"_id,omitempty" json:"id"`
	Title          string    `bson:"title" json:"title"`
	Text           string    `bson:"text" json:"text"`
	Date           string    `bson:"date" json:"date"`
	DateNormalized time.Time `bson:"date_normalized" json:"date_normalized"`
	URL            string    `bson:"url" json:"url"`
	Source         string    `bson:"source" json:"source"`
	Language       string    `bson:"language" json:"language"`
	Tema           string    `bson:"tema,omitempty" json:"tema,omitempty"`
	ContentHash    string    `bson:"content_hash" json:"content_hash"`
	CleanedAt      time.Time `bson:"cleaned_at" json:"cleaned_at"`
}

// IsValid valida que el artículo limpiado tenga los campos mínimos requeridos
func (c *CleanedArticle) IsValid() bool {
	return c.Title != "" && c.Text != "" && c.URL != "" && c.ContentHash != ""
}
