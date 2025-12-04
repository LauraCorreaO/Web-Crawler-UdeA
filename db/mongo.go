package db

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var MongoClient *mongo.Client

func Connect() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI("mongodb://localhost:27017"))
	if err != nil {
		return err
	}

	err = client.Ping(ctx, nil)
	if err != nil {
		return err
	}

	fmt.Println("conectado a MongoDB")
	MongoClient = client

	if err := createIndexes(); err != nil {
		log.Printf("error creando índices: %v", err)
	}

	return nil
}

func createIndexes() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rawCollection := GetCollection("raw_articles")
	_, err := rawCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "content_hash", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		log.Printf("indice raw_articles ya existe o error: %v", err)
	}

	semanticCollection := GetCollection("semantic_articles")
	_, err = semanticCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "content_hash", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		log.Printf("indice semantic_articles ya existe o error: %v", err)
	}

	fmt.Println("indices únicos verificados")
	return nil
}

func GetCollection(name string) *mongo.Collection {
	return MongoClient.Database("crawler_db").Collection(name)
}

func Disconnect() error {
	if MongoClient == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return MongoClient.Disconnect(ctx)
}
