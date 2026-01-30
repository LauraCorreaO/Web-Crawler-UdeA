package domain

import "time"

// SemanticArticle representa un artículo con información semántica extraída
type SemanticArticle struct {
	ID             string    `bson:"_id,omitempty" json:"id"`
	Title          string    `bson:"title" json:"title"`
	Text           string    `bson:"text" json:"text"`
	Date           string    `bson:"date" json:"date"`
	DateNormalized time.Time `bson:"date_normalized" json:"date_normalized"`
	URL            string    `bson:"url" json:"url"`
	Source         string    `bson:"source" json:"source"`
	Language       string    `bson:"language" json:"language"`
	ContentHash    string    `bson:"content_hash" json:"content_hash"`

	// Vínculo con UdeA
	UdeALink UdeALink `bson:"udea_link" json:"udea_link"`

	// Contenido específico y stakeholders (Estructura completa de Gemini)
	UdeaEntities    map[string]interface{} `bson:"udea_entities" json:"udea_entities"`
	SpecificContent map[string]interface{} `bson:"specific_content" json:"specific_content"`
	Stakeholders    map[string]interface{} `bson:"stakeholders" json:"stakeholders"`
	Impact          map[string]interface{} `bson:"impact" json:"impact"`

	// Nota: SentimentAnalysis e ImpactScore ahora están en colecciones separadas
	// Se pueden obtener mediante los repositorios correspondientes usando content_hash

	ExtractedAt time.Time `bson:"extracted_at" json:"extracted_at"`
}

// UdeALink representa el vínculo del artículo con la Universidad de Antioquia
type UdeALink struct {
	HasDirectMention     bool     `bson:"has_direct_mention" json:"has_direct_mention"`
	HasResearcherMention bool     `bson:"has_researcher_mention" json:"has_researcher_mention"`
	HasGroupMention      bool     `bson:"has_group_mention" json:"has_group_mention"`
	HasInstitutionalRole bool     `bson:"has_institutional_role" json:"has_institutional_role"`
	HasScientificOutput  bool     `bson:"has_scientific_output" json:"has_scientific_output"`
	LinkStrength         float64  `bson:"link_strength" json:"link_strength"`
	LinkReasons          []string `bson:"link_reasons" json:"link_reasons"`
}
