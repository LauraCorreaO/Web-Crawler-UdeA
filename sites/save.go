package sites

import (
	"context"
	"crawler/db"
	"fmt"
)

func SaveArticles(list []Article) int {
	col := db.GetCollection("articles")
	count := 0

	for _, a := range list {
		// Insertar documento
		_, err := col.InsertOne(context.TODO(), a)

		if err == nil {
			count++
		} else {
			fmt.Println("Error guardando artículo:", err)
		}
	}

	return count
}
