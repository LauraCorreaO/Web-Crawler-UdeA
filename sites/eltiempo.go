package sites

import (
	"context"
	"crawler/db"
	"fmt"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

type Article struct {
	Title  string
	Text   string
	Date   string
	URL    string
	Source string
}

func CrawlElTiempo(keyword string) []Article {

	var articles []Article

	// --- CONFIGURAR COLLY ---
	c := colly.NewCollector(
		colly.AllowedDomains("www.eltiempo.com", "eltiempo.com"),
		colly.UserAgent("Mozilla/5.0 (compatible; Googlebot/2.1)"),
	)

	c.Limit(&colly.LimitRule{
		DomainGlob:  "*eltiempo.*",
		Parallelism: 3,
		RandomDelay: 2,
	})

	visited := make(map[string]bool)

	// CAPTURAR LINKS VALIDOS DESDE LOS RESULTADOS
	c.OnHTML("h3.c-article__title a, a.page-link", func(e *colly.HTMLElement) {
		url := e.Attr("href")

		if strings.HasPrefix(url, "/") {
			url = "https://www.eltiempo.com" + url
		}

		if visited[url] {
			return
		}

		visited[url] = true

		fmt.Println("Encontrado artículo:", url)

		e.Request.Visit(url)
	})

	// EXTRAER UN ARTÍCULO COMPLETO
	c.OnHTML("article", func(e *colly.HTMLElement) {

		// TITULO
		titleSelectors := []string{
			"h1.c-article_title",
			"h1.titulo",
			"h1",
		}

		title := ""
		for _, sel := range titleSelectors {
			title = strings.TrimSpace(e.DOM.Find(sel).First().Text())
			if title != "" {
				break
			}
		}

		// FECHA
		dateSelectors := []string{
			"time",
			".c-article__fecha",
			"span.published-at",
			".fecha-publicacion",
		}

		date := ""
		for _, sel := range dateSelectors {
			date = strings.TrimSpace(e.DOM.Find(sel).First().Text())
			if date != "" {
				break
			}
		}

		// TEXTO
		var text strings.Builder

		bodySelectors := []string{
			"section.u-estructura__cuerpo",
			"div.c-cuerpo",
		}

		for _, sel := range bodySelectors {
			e.DOM.Find(sel).Each(func(_ int, s *goquery.Selection) {
				paragraph := strings.TrimSpace(s.Text())
				if paragraph != "" {
					text.WriteString(paragraph + "\n")
				}
			})
			if text.Len() > 0 {
				break
			}
		}

		if title == "" || text.Len() == 0 {
			return
		}

		a := Article{
			Title:  title,
			Text:   text.String(),
			Date:   date,
			URL:    e.Request.URL.String(),
			Source: e.Request.URL.String(),
		}

		//   GUARDAR EN MONGODB
		fmt.Println("Extraído:", title)

		// Obtener colección
		collection := db.GetCollection("articles")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := collection.InsertOne(ctx, a)
		if err != nil {
			fmt.Println("Error guardando en MongoDB:", err)
		} else {
			fmt.Println("Guardado en MongoDB")
		}

		articles = append(articles, a)
	})

	// LOG DE REQUESTS
	c.OnRequest(func(r *colly.Request) {
		fmt.Println("Visitando:", r.URL.String())
	})

	// URL inicial
	searchURL := "https://www.eltiempo.com/buscar?q=" + keyword
	fmt.Println("Iniciando búsqueda en:", searchURL)

	c.Visit(searchURL)

	return articles
}
