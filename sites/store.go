package sites

import (
	"context"
	"crawler/db"
	"time"
)

func SaveArticle(a Article) error {

	collection := db.GetCollection("articles")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := collection.InsertOne(ctx, a)
	return err
}
