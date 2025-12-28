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

// Connect conecta a MongoDB usando la URI proporcionada
func Connect(uri string) (*mongo.Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}

	err = client.Ping(ctx, nil)
	if err != nil {
		return nil, err
	}

	fmt.Println("Conectado a MongoDB")
	MongoClient = client

	if err := createIndexes(client); err != nil {
		log.Printf("error creando índices: %v", err)
	}

	return client, nil
}

// createIndexes crea los índices necesarios
func createIndexes(client *mongo.Client) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db := client.Database("crawler_db")

	// Índice para raw_articles
	rawCollection := db.Collection("raw_articles")
	_, err := rawCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "content_hash", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		log.Printf("índice raw_articles ya existe o error: %v", err)
	}

	// Índice para semantic_articles
	semanticCollection := db.Collection("semantic_articles")
	_, err = semanticCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "content_hash", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		log.Printf("índice semantic_articles ya existe o error: %v", err)
	}

	fmt.Println("Índices únicos verificados")
	return nil
}

// GetCollection obtiene una colección de MongoDB
func GetCollection(name string) *mongo.Collection {
	if MongoClient == nil {
		return nil
	}
	return MongoClient.Database("crawler_db").Collection(name)
}

// Disconnect desconecta de MongoDB
func Disconnect() error {
	if MongoClient == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return MongoClient.Disconnect(ctx)
}
