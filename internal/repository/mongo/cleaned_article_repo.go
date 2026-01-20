package mongo

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type cleanedArticleRepository struct {
	collection *mongo.Collection
}

// NewCleanedArticleRepository crea una nueva instancia del repositorio de artículos limpiados
func NewCleanedArticleRepository(client *mongo.Client, dbName string) repository.CleanedArticleRepository {
	return &cleanedArticleRepository{
		collection: client.Database(dbName).Collection("raw_articles"),
	}
}

func (r *cleanedArticleRepository) Save(ctx context.Context, article *domain.CleanedArticle) error {
	if article.ContentHash == "" {
		return fmt.Errorf("content_hash es requerido")
	}

	article.CleanedAt = time.Now()

	// Verificar si ya existe
	exists, err := r.ExistsByHash(ctx, article.ContentHash)
	if err != nil {
		return fmt.Errorf("error verificando duplicados: %w", err)
	}
	if exists {
		return fmt.Errorf("artículo duplicado (hash: %s)", article.ContentHash)
	}

	_, err = r.collection.InsertOne(ctx, article)
	return err
}

func (r *cleanedArticleRepository) SaveOrUpdate(ctx context.Context, article *domain.CleanedArticle) error {
	if article.ContentHash == "" {
		return fmt.Errorf("content_hash es requerido")
	}

	article.CleanedAt = time.Now()

	filter := bson.M{"content_hash": article.ContentHash}
	update := bson.M{"$set": article}
	opts := options.Update().SetUpsert(true)

	_, err := r.collection.UpdateOne(ctx, filter, update, opts)
	return err
}

func (r *cleanedArticleRepository) FindByHash(ctx context.Context, hash string) (*domain.CleanedArticle, error) {
	var article domain.CleanedArticle
	err := r.collection.FindOne(ctx, bson.M{"content_hash": hash}).Decode(&article)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &article, nil
}

func (r *cleanedArticleRepository) ExistsByHash(ctx context.Context, hash string) (bool, error) {
	count, err := r.collection.CountDocuments(ctx, bson.M{"content_hash": hash})
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *cleanedArticleRepository) FindBySource(ctx context.Context, source string, limit int) ([]*domain.CleanedArticle, error) {
	filter := bson.M{}
	if source != "" {
		filter["source"] = source
	}

	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"cleaned_at": -1})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []*domain.CleanedArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *cleanedArticleRepository) FindByTheme(ctx context.Context, theme string, limit int) ([]*domain.CleanedArticle, error) {
	filter := bson.M{}
	if theme != "" {
		filter["tema"] = theme
	}

	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"cleaned_at": -1})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []*domain.CleanedArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *cleanedArticleRepository) FindBySourceAndTheme(ctx context.Context, source, theme string, limit int) ([]*domain.CleanedArticle, error) {
	filter := bson.M{}
	if source != "" {
		filter["source"] = source
	}
	if theme != "" {
		filter["tema"] = theme
	}

	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"cleaned_at": -1})

	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []*domain.CleanedArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *cleanedArticleRepository) GetAll(ctx context.Context, limit, skip int) ([]*domain.CleanedArticle, error) {
	opts := options.Find().
		SetLimit(int64(limit)).
		SetSkip(int64(skip)).
		SetSort(bson.M{"cleaned_at": -1})

	cursor, err := r.collection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []*domain.CleanedArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (r *cleanedArticleRepository) CountBySource(ctx context.Context, source string) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"source": source})
}

func (r *cleanedArticleRepository) CountAll(ctx context.Context) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{})
}

func (r *cleanedArticleRepository) GetRandom(ctx context.Context) (*domain.CleanedArticle, error) {
	pipeline := []bson.M{
		{"$sample": bson.M{"size": 1}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []domain.CleanedArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	if len(articles) == 0 {
		return nil, fmt.Errorf("no hay artículos en raw_articles")
	}

	return &articles[0], nil
}
