package domain

import "time"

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

	Source       string    `bson:"source" json:"source"`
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
