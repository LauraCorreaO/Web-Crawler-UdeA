package domain

import "time"

// SemanticArticle representa un artículo con información semántica extraída
type SemanticArticle struct {
	ID            string    `bson:"_id,omitempty" json:"id"`
	Title         string    `bson:"title" json:"title"`
	Text          string    `bson:"text" json:"text"`
	Date          string    `bson:"date" json:"date"`
	DateNormalized time.Time `bson:"date_normalized" json:"date_normalized"`
	URL           string    `bson:"url" json:"url"`
	Source        string    `bson:"source" json:"source"`
	Language      string    `bson:"language" json:"language"`
	ContentHash   string    `bson:"content_hash" json:"content_hash"`

	// Entidades extraídas
	Researchers     []string `bson:"researchers" json:"researchers"`
	ResearchGroups  []string `bson:"research_groups" json:"research_groups"`
	Faculties       []string `bson:"faculties" json:"faculties"`
	Centers         []string `bson:"centers" json:"centers"`
	ScientificAreas []string `bson:"scientific_areas" json:"scientific_areas"`
	Organizations   []string `bson:"organizations" json:"organizations"`
	Populations     []string `bson:"populations" json:"populations"`
	Categories      []string `bson:"categories" json:"categories"`

	// Vínculo con UdeA
	UdeALink UdeALink `bson:"udea_link" json:"udea_link"`

	// Información de investigación (de AI)
	ResearchInfo ResearchInfo `bson:"research_info" json:"research_info"`

	// Análisis de sentimiento (se agrega después)
	SentimentAnalysis SentimentAnalysis `bson:"sentiment_analysis" json:"sentiment_analysis"`

	// Impact Score (se agrega después)
	ImpactScore ImpactScore `bson:"impact_score" json:"impact_score"`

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

// ResearchInfo contiene información extraída por AI sobre la investigación
type ResearchInfo struct {
	StudyDescription string   `bson:"study_description" json:"study_description"`
	Findings         []string `bson:"findings" json:"findings"`
	Project          string   `bson:"project" json:"project"`
	Results          []string `bson:"results" json:"results"`
	SocialImpact     string   `bson:"social_impact" json:"social_impact"`
	ResearchSummary  string   `bson:"research_summary" json:"research_summary"`
}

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

	IsCrisis       bool   `bson:"is_crisis" json:"is_crisis"`
	IsBreakthrough bool   `bson:"is_breakthrough" json:"is_breakthrough"`
	RequiresAction bool   `bson:"requires_action" json:"requires_action"`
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

// ImpactScore representa el score de impacto calculado
type ImpactScore struct {
	TotalScore float64 `bson:"total_score" json:"total_score"`

	UdeARelevance     ComponentScore `bson:"udea_relevance" json:"udea_relevance"`
	ThematicImpact    ComponentScore `bson:"thematic_impact" json:"thematic_impact"`
	SentimentScore    ComponentScore `bson:"sentiment_score" json:"sentiment_score"`
	MediaReach        ComponentScore `bson:"media_reach" json:"media_reach"`
	ContributionDepth ComponentScore `bson:"contribution_depth" json:"contribution_depth"`

	MediaExposure     float64 `bson:"media_exposure" json:"media_exposure"`
	SentimentPolarity float64 `bson:"sentiment_polarity" json:"sentiment_polarity"`
	PolicyInfluence   float64 `bson:"policy_influence" json:"policy_influence"`
	EngagementScore   float64 `bson:"engagement_score" json:"engagement_score"`

	IIS float64 `bson:"iis" json:"iis"`

	CalculatedAt time.Time `bson:"calculated_at" json:"calculated_at"`
	Version      string    `bson:"version" json:"version"`
}

// ComponentScore representa un componente individual del score
type ComponentScore struct {
	Score       float64  `bson:"score" json:"score"`
	Weight      float64  `bson:"weight" json:"weight"`
	Explanation string   `bson:"explanation" json:"explanation"`
	Factors     []string `bson:"factors" json:"factors"`
}

