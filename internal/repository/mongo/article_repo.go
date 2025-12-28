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

type articleRepository struct {
	collection *mongo.Collection
}

// NewArticleRepository crea una nueva instancia del repositorio de artículos
func NewArticleRepository(client *mongo.Client, dbName string) repository.ArticleRepository {
	return &articleRepository{
		collection: client.Database(dbName).Collection("articles"),
	}
}

func (r *articleRepository) Save(ctx context.Context, article *domain.Article) error {
	article.SetHash()
	article.CreatedAt = time.Now()
	
	// Verificar si ya existe
	existing, _ := r.FindByHash(ctx, article.ContentHash)
	if existing != nil {
		return fmt.Errorf("artículo ya existe con hash: %s", article.ContentHash)
	}
	
	_, err := r.collection.InsertOne(ctx, article)
	return err
}

func (r *articleRepository) SaveOrUpdate(ctx context.Context, article *domain.Article) error {
	article.SetHash()
	article.CreatedAt = time.Now()
	
	filter := bson.M{"content_hash": article.ContentHash}
	update := bson.M{"$set": article}
	opts := options.Update().SetUpsert(true)
	
	_, err := r.collection.UpdateOne(ctx, filter, update, opts)
	return err
}

func (r *articleRepository) FindByHash(ctx context.Context, hash string) (*domain.Article, error) {
	var article domain.Article
	err := r.collection.FindOne(ctx, bson.M{"content_hash": hash}).Decode(&article)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &article, nil
}

func (r *articleRepository) FindBySource(ctx context.Context, source string, limit int) ([]*domain.Article, error) {
	filter := bson.M{}
	if source != "" {
		filter["source"] = source
	}
	
	opts := options.Find().SetLimit(int64(limit)).SetSort(bson.M{"created_at": -1})
	
	cursor, err := r.collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	
	var articles []*domain.Article
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}
	
	return articles, nil
}

func (r *articleRepository) FindByURL(ctx context.Context, url string) (*domain.Article, error) {
	var article domain.Article
	err := r.collection.FindOne(ctx, bson.M{"url": url}).Decode(&article)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &article, nil
}

func (r *articleRepository) GetAll(ctx context.Context, limit, skip int) ([]*domain.Article, error) {
	opts := options.Find().
		SetLimit(int64(limit)).
		SetSkip(int64(skip)).
		SetSort(bson.M{"created_at": -1})
	
	cursor, err := r.collection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	
	var articles []*domain.Article
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}
	
	return articles, nil
}

func (r *articleRepository) CountBySource(ctx context.Context, source string) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"source": source})
}

func (r *articleRepository) CountAll(ctx context.Context) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{})
}

