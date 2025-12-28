package mongo

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type semanticArticleRepository struct {
	collection *mongo.Collection
}

// NewSemanticArticleRepository crea una nueva instancia del repositorio de artículos semánticos
func NewSemanticArticleRepository(client *mongo.Client, dbName string) repository.SemanticArticleRepository {
	return &semanticArticleRepository{
		collection: client.Database(dbName).Collection("semantic_articles"),
	}
}

func (r *semanticArticleRepository) Save(ctx context.Context, article *domain.SemanticArticle) error {
	filter := bson.M{"content_hash": article.ContentHash}
	update := bson.M{"$set": article}
	opts := options.Update().SetUpsert(true)

	_, err := r.collection.UpdateOne(ctx, filter, update, opts)
	return err
}

func (r *semanticArticleRepository) FindByHash(ctx context.Context, hash string) (*domain.SemanticArticle, error) {
	var article domain.SemanticArticle
	err := r.collection.FindOne(ctx, bson.M{"content_hash": hash}).Decode(&article)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &article, nil
}

func (r *semanticArticleRepository) FindBySentiment(ctx context.Context, sentiment string, limit int) ([]*domain.SemanticArticle, error) {
	filter := bson.M{"sentiment_analysis.overall_sentiment": sentiment}
	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"extracted_at": -1})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []*domain.SemanticArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *semanticArticleRepository) FindTopByImpact(ctx context.Context, limit int, scoreType string) ([]*domain.SemanticArticle, error) {
	sortField := "impact_score.total_score"
	if scoreType == "iis" {
		sortField = "impact_score.iis"
	}

	opts := options.Find().
		SetSort(bson.D{{Key: sortField, Value: -1}}).
		SetLimit(int64(limit))

	cursor, err := r.collection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []*domain.SemanticArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *semanticArticleRepository) CountBySentiment(ctx context.Context, sentiment string) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"sentiment_analysis.overall_sentiment": sentiment})
}

func (r *semanticArticleRepository) GetSentimentStats(ctx context.Context) (map[string]interface{}, error) {
	// Contar por sentimiento
	positive, _ := r.collection.CountDocuments(ctx, bson.M{"sentiment_analysis.overall_sentiment": "positive"})
	negative, _ := r.collection.CountDocuments(ctx, bson.M{"sentiment_analysis.overall_sentiment": "negative"})
	neutral, _ := r.collection.CountDocuments(ctx, bson.M{"sentiment_analysis.overall_sentiment": "neutral"})

	// Crisis y avances
	crisis, _ := r.collection.CountDocuments(ctx, bson.M{"sentiment_analysis.is_crisis": true})
	breakthroughs, _ := r.collection.CountDocuments(ctx, bson.M{"sentiment_analysis.is_breakthrough": true})
	actionRequired, _ := r.collection.CountDocuments(ctx, bson.M{"sentiment_analysis.requires_action": true})

	total := positive + negative + neutral

	var positivePercentage, negativePercentage, neutralPercentage float64
	if total > 0 {
		positivePercentage = float64(positive) / float64(total) * 100
		negativePercentage = float64(negative) / float64(total) * 100
		neutralPercentage = float64(neutral) / float64(total) * 100
	}

	stats := map[string]interface{}{
		"total": total,
		"by_sentiment": map[string]interface{}{
			"positive":            positive,
			"negative":            negative,
			"neutral":             neutral,
			"positive_percentage": positivePercentage,
			"negative_percentage": negativePercentage,
			"neutral_percentage":  neutralPercentage,
		},
		"special_categories": map[string]int64{
			"crisis":          crisis,
			"breakthroughs":   breakthroughs,
			"action_required": actionRequired,
		},
	}

	return stats, nil
}

func (r *semanticArticleRepository) GetImpactStats(ctx context.Context) (map[string]interface{}, error) {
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

	cursor, err := r.collection.Aggregate(ctx, pipeline)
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

		count, _ := r.collection.CountDocuments(ctx, bson.M{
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

func (r *semanticArticleRepository) UpdateImpactScore(ctx context.Context, hash string, score domain.ImpactScore) error {
	filter := bson.M{"content_hash": hash}
	update := bson.M{
		"$set": bson.M{
			"impact_score": score,
		},
	}

	_, err := r.collection.UpdateOne(ctx, filter, update)
	return err
}

// Helper para convertir bson.M a map[string]interface{}
func convertBSONM(m bson.M) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range m {
		if d, ok := v.(primitive.D); ok {
			result[k] = convertBSOND(d)
		} else {
			result[k] = v
		}
	}
	return result
}

func convertBSOND(d primitive.D) map[string]interface{} {
	result := make(map[string]interface{})
	for _, e := range d {
		result[e.Key] = e.Value
	}
	return result
}
