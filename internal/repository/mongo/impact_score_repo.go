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

type impactScoreRepository struct {
	collection   *mongo.Collection
	semanticRepo repository.SemanticArticleRepository // Para hacer joins por source
}

// NewImpactScoreRepository crea una nueva instancia del repositorio de impact scores
func NewImpactScoreRepository(client *mongo.Client, dbName string, semanticRepo repository.SemanticArticleRepository) repository.ImpactScoreRepository {
	return &impactScoreRepository{
		collection:   client.Database(dbName).Collection("impact_scores"),
		semanticRepo: semanticRepo,
	}
}

func (r *impactScoreRepository) Save(ctx context.Context, score *domain.ImpactScoreDocument) error {
	now := time.Now()
	if score.ID == "" {
		score.CreatedAt = now
	}
	score.UpdatedAt = now

	filter := bson.M{"content_hash": score.ContentHash}
	
	// Convertir a bson.M y excluir _id
	scoreBytes, err := bson.Marshal(score)
	if err != nil {
		return err
	}
	
	var scoreMap bson.M
	if err := bson.Unmarshal(scoreBytes, &scoreMap); err != nil {
		return err
	}
	
	delete(scoreMap, "_id")
	delete(scoreMap, "id")
	
	update := bson.M{"$set": scoreMap}
	opts := options.Update().SetUpsert(true)

	_, err = r.collection.UpdateOne(ctx, filter, update, opts)
	return err
}

func (r *impactScoreRepository) FindByHash(ctx context.Context, hash string) (*domain.ImpactScoreDocument, error) {
	var score domain.ImpactScoreDocument
	err := r.collection.FindOne(ctx, bson.M{"content_hash": hash}).Decode(&score)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &score, nil
}

func (r *impactScoreRepository) FindBySource(ctx context.Context, source string, limit int) ([]*domain.ImpactScoreDocument, error) {
	// Primero obtener los content_hash de los artículos semánticos con ese source
	semanticArticles, err := r.semanticRepo.FindBySource(ctx, source, limit)
	if err != nil {
		return nil, err
	}

	if len(semanticArticles) == 0 {
		return []*domain.ImpactScoreDocument{}, nil
	}

	// Extraer content_hashes
	hashes := make([]string, 0, len(semanticArticles))
	for _, article := range semanticArticles {
		hashes = append(hashes, article.ContentHash)
	}

	// Buscar impact scores por esos hashes
	filter := bson.M{"content_hash": bson.M{"$in": hashes}}
	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"updated_at": -1})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var scores []*domain.ImpactScoreDocument
	if err := cursor.All(ctx, &scores); err != nil {
		return nil, err
	}

	return scores, nil
}

func (r *impactScoreRepository) FindTopByImpact(ctx context.Context, limit int, scoreType string) ([]*domain.ImpactScoreDocument, error) {
	sortField := "total_score"
	if scoreType == "iis" {
		sortField = "iis"
	}

	opts := options.Find().
		SetSort(bson.M{sortField: -1}).
		SetLimit(int64(limit))

	cursor, err := r.collection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var scores []*domain.ImpactScoreDocument
	if err := cursor.All(ctx, &scores); err != nil {
		return nil, err
	}

	return scores, nil
}

func (r *impactScoreRepository) GetImpactStats(ctx context.Context) (map[string]interface{}, error) {
	// Pipeline de agregación para estadísticas
	pipeline := []bson.M{
		{
			"$group": bson.M{
				"_id":             nil,
				"avg_total_score": bson.M{"$avg": "$total_score"},
				"max_total_score": bson.M{"$max": "$total_score"},
				"min_total_score": bson.M{"$min": "$total_score"},
				"avg_iis":         bson.M{"$avg": "$iis"},
				"max_iis":         bson.M{"$max": "$iis"},
				"min_iis":         bson.M{"$min": "$iis"},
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
			"message": "No hay impact scores procesados",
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
			"total_score": bson.M{
				"$gte": min,
				"$lt":  max,
			},
		})
		ranges[rangeKey] = count
	}

	stats["distribution"] = ranges

	return stats, nil
}

