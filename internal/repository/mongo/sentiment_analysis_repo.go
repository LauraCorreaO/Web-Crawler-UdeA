package mongo

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type sentimentAnalysisRepository struct {
	collection   *mongo.Collection
	semanticRepo repository.SemanticArticleRepository // Para hacer joins por source
}

// NewSentimentAnalysisRepository crea una nueva instancia del repositorio de análisis de sentimiento
func NewSentimentAnalysisRepository(client *mongo.Client, dbName string, semanticRepo repository.SemanticArticleRepository) repository.SentimentAnalysisRepository {
	return &sentimentAnalysisRepository{
		collection:   client.Database(dbName).Collection("sentiment_analyses"),
		semanticRepo: semanticRepo,
	}
}

func (r *sentimentAnalysisRepository) Save(ctx context.Context, analysis *domain.SentimentAnalysisDocument) error {
	now := time.Now()
	if analysis.ID == "" {
		analysis.CreatedAt = now
	}
	analysis.UpdatedAt = now

	filter := bson.M{"content_hash": analysis.ContentHash}

	// Convertir a bson.M y excluir _id
	analysisBytes, err := bson.Marshal(analysis)
	if err != nil {
		return err
	}

	var analysisMap bson.M
	if err := bson.Unmarshal(analysisBytes, &analysisMap); err != nil {
		return err
	}

	delete(analysisMap, "_id")
	delete(analysisMap, "id")

	update := bson.M{"$set": analysisMap}
	opts := options.Update().SetUpsert(true)

	_, err = r.collection.UpdateOne(ctx, filter, update, opts)
	return err
}

func (r *sentimentAnalysisRepository) FindByHash(ctx context.Context, hash string) (*domain.SentimentAnalysisDocument, error) {
	var analysis domain.SentimentAnalysisDocument
	err := r.collection.FindOne(ctx, bson.M{"content_hash": hash}).Decode(&analysis)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &analysis, nil
}

func (r *sentimentAnalysisRepository) FindBySource(ctx context.Context, source string, limit int) ([]*domain.SentimentAnalysisDocument, error) {
	// Primero obtener los content_hash de los artículos semánticos con ese source
	semanticArticles, err := r.semanticRepo.FindBySource(ctx, source, limit)
	if err != nil {
		return nil, err
	}

	if len(semanticArticles) == 0 {
		return []*domain.SentimentAnalysisDocument{}, nil
	}

	// Extraer content_hashes
	hashes := make([]string, 0, len(semanticArticles))
	for _, article := range semanticArticles {
		hashes = append(hashes, article.ContentHash)
	}

	// Buscar análisis de sentimiento por esos hashes
	filter := bson.M{"content_hash": bson.M{"$in": hashes}}
	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"updated_at": -1})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var analyses []*domain.SentimentAnalysisDocument
	if err := cursor.All(ctx, &analyses); err != nil {
		return nil, err
	}

	return analyses, nil
}

func (r *sentimentAnalysisRepository) FindBySentiment(ctx context.Context, sentiment string, limit int) ([]*domain.SentimentAnalysisDocument, error) {
	filter := bson.M{"overall_sentiment": sentiment}
	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"updated_at": -1})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var analyses []*domain.SentimentAnalysisDocument
	if err := cursor.All(ctx, &analyses); err != nil {
		return nil, err
	}

	return analyses, nil
}

func (r *sentimentAnalysisRepository) CountBySentiment(ctx context.Context, sentiment string) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"overall_sentiment": sentiment})
}

func (r *sentimentAnalysisRepository) GetSentimentStats(ctx context.Context) (map[string]interface{}, error) {
	// Contar por sentimiento
	positive, _ := r.collection.CountDocuments(ctx, bson.M{"overall_sentiment": "positive"})
	negative, _ := r.collection.CountDocuments(ctx, bson.M{"overall_sentiment": "negative"})
	neutral, _ := r.collection.CountDocuments(ctx, bson.M{"overall_sentiment": "neutral"})

	// Crisis y avances
	crisis, _ := r.collection.CountDocuments(ctx, bson.M{"is_crisis": true})
	breakthroughs, _ := r.collection.CountDocuments(ctx, bson.M{"is_breakthrough": true})
	actionRequired, _ := r.collection.CountDocuments(ctx, bson.M{"requires_action": true})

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
