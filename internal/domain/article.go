package domain

import (
	"crypto/sha256"
	"fmt"
	"time"
)

// Article representa un artículo extraído de un sitio web
type Article struct {
	ID          string    `bson:"_id,omitempty" json:"id"`
	Title       string    `bson:"title" json:"title"`
	Text        string    `bson:"text" json:"text"`
	Date        string    `bson:"date" json:"date"`
	DateParsed  time.Time `bson:"date_parsed,omitempty" json:"date_parsed,omitempty"`
	URL         string    `bson:"url" json:"url"`
	Source      string    `bson:"source" json:"source"`
	ContentHash string    `bson:"content_hash,omitempty" json:"content_hash,omitempty"`
	CreatedAt   time.Time `bson:"created_at,omitempty" json:"created_at,omitempty"`
}

// GenerateHash genera un hash único basado en el contenido del artículo
func (a *Article) GenerateHash() string {
	content := fmt.Sprintf("%s|%s|%s", a.URL, a.Title, a.Source)
	hash := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", hash)
}

// SetHash asigna el hash al artículo si no existe
func (a *Article) SetHash() {
	if a.ContentHash == "" {
		a.ContentHash = a.GenerateHash()
	}
}

// IsValid valida que el artículo tenga los campos mínimos requeridos
func (a *Article) IsValid() bool {
	return a.Title != "" && a.Text != "" && a.URL != ""
}
