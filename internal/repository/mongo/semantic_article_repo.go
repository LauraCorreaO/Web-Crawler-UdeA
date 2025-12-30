package mongo

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"

	"go.mongodb.org/mongo-driver/bson"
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

	// Convertir artículo a bson.M y excluir el campo _id para evitar error de campo inmutable
	articleBytes, err := bson.Marshal(article)
	if err != nil {
		return err
	}

	var articleMap bson.M
	if err := bson.Unmarshal(articleBytes, &articleMap); err != nil {
		return err
	}

	// Eliminar el campo _id si existe (no se puede actualizar)
	delete(articleMap, "_id")
	delete(articleMap, "id")

	update := bson.M{"$set": articleMap}
	opts := options.Update().SetUpsert(true)

	_, err = r.collection.UpdateOne(ctx, filter, update, opts)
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

func (r *semanticArticleRepository) FindBySource(ctx context.Context, source string, limit int) ([]*domain.SemanticArticle, error) {
	filter := bson.M{}
	if source != "" {
		filter["source"] = source
	}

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
