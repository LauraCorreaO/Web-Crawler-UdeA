package sites

import (
	"context"
	"crawler/db"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

func CrawlElColombiano(keyword string) []Article {

	var articles []Article
	visited := make(map[string]bool)

	maxArticles := 300
	articleCount := 0

	checkLimit := func() bool {
		return articleCount >= maxArticles
	}

	encodedQuery := url.QueryEscape(keyword)

	// Rango de fechas amplio
	dateStart := "19800101"
	dateEnd := "20300101"

	searchURL := fmt.Sprintf(
		"https://www.elcolombiano.com/busquedas/-/search/%s/false/false/%s/%s/date/true/true/0/0/meta/0/0/0/1",
		encodedQuery,
		dateStart,
		dateEnd,
	)

	fmt.Println("Buscando en:", searchURL)

	// Configurar Colly
	c := colly.NewCollector(
		colly.AllowedDomains("www.elcolombiano.com", "elcolombiano.com"),
		colly.UserAgent("Mozilla/5.0"),
	)

	c.Limit(&colly.LimitRule{
		DomainGlob:  "*elcolombiano.*",
		Parallelism: 2,
		RandomDelay: 2 * time.Second,
	})

	// CAPTURAR URLS SOLO DE LA PÁGINA DE BÚSQUEDA

	c.OnHTML("a[target=\"_blank\"]", func(e *colly.HTMLElement) {

		if checkLimit() {
			return
		}

		// Solo desde la página de búsqueda
		if !strings.Contains(e.Request.URL.String(), "busquedas") {
			return
		}

		urlStr := e.Attr("href")

		if urlStr == "" || urlStr == "#" {
			return
		}

		if strings.HasPrefix(urlStr, "/") {
			urlStr = "https://www.elcolombiano.com" + urlStr
		}

		// Evitar enlaces basura
		skip := []string{"facebook", "twitter", "instagram", "youtube", "/tag/", "opinion", "podcast", "columnistas"}
		for _, s := range skip {
			if strings.Contains(urlStr, s) {
				return
			}
		}

		// Detectar noticias reales por secciones
		sections := []string{
			"/antioquia", "/colombia", "/nacional",
			"/internacional", "/cultura", "/tecnologia",
			"/medio-ambiente", "/economia", "/deportes",
		}
		isNews := false
		for _, sec := range sections {
			if strings.Contains(urlStr, sec) {
				isNews = true
				break
			}
		}

		if !isNews {
			return
		}

		if visited[urlStr] {
			return
		}
		visited[urlStr] = true

		fmt.Println("Visitando artículo:", urlStr)
		e.Request.Visit(urlStr)
	})

	// EXTRAER DATOS DE CADA ARTÍCULO
	c.OnHTML("body", func(e *colly.HTMLElement) {

		if checkLimit() {
			return
		}

		title := strings.TrimSpace(e.DOM.Find("h1").Text())

		// EXTRAER FECHA CON MÚLTIPLES SELECTORES
		dateSelectors := []string{
			"span.hora-noticia-busqueda",
			"time",
			"span[data-date]",
			".fecha",
			".published-date",
			".c-article__fecha",
			"span.fecha-publicacion",
		}

		date := ""
		for _, sel := range dateSelectors {
			elem := e.DOM.Find(sel).First()
			// Intentar obtener del atributo datetime primero
			if dt, exists := elem.Attr("datetime"); exists && dt != "" {
				date = dt
				break
			}
			// Si no, usar el texto del elemento
			if text := strings.TrimSpace(elem.Text()); text != "" {
				date = text
				break
			}
		}

		// DEBUG: mostrar qué se encontró
		if date == "" {
			fmt.Printf("ALERTA: No se encontró fecha para: %s\n", title)
		}

		var text strings.Builder
		e.DOM.Find("div.paragraph p").Each(func(_ int, s *goquery.Selection) {
			t := strings.TrimSpace(s.Text())
			if t != "" {
				text.WriteString(t + "\n")
			}
		})

		if title == "" || text.Len() == 0 {
			return
		}

		// Relevancia por keyword
		full := strings.ToLower(title + " " + text.String())
		words := strings.Fields(strings.ToLower(keyword))

		relevant := false
		for _, w := range words {
			if strings.Contains(full, w) {
				relevant = true
				break
			}
		}

		if !relevant {
			fmt.Println("Descartado (no relevante):", title)
			return
		}

		article := Article{
			Title:  title,
			Text:   text.String(),
			Date:   date,
			URL:    e.Request.URL.String(),
			Source: "El Colombiano",
		}

		fmt.Println("Extraído:", title)
		articleCount++
		articles = append(articles, article)

		// GUARDAR DIRECTAMENTE EN MONGODB
		coll := db.GetCollection("articles")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := coll.InsertOne(ctx, article)
		if err != nil {
			fmt.Println("Error al guardar:", err)
		} else {
			fmt.Printf("Guardado en MongoDB (%d/%d)\n", articleCount, maxArticles)
		}
	})

	c.OnRequest(func(r *colly.Request) {
		fmt.Println("Visitando:", r.URL.String())
	})

	// Iterar por múltiples páginas de búsqueda
	pageNum := 1
	for pageNum <= 50 && articleCount < maxArticles { // Máximo 50 páginas
		searchURL := fmt.Sprintf(
			"https://www.elcolombiano.com/busquedas/-/search/%s/false/false/%s/%s/date/true/true/0/0/meta/0/0/0/%d",
			encodedQuery,
			dateStart,
			dateEnd,
			pageNum,
		)

		fmt.Printf("\n📄 Página %d - Buscando en: %s\n", pageNum, searchURL)
		c.Visit(searchURL)

		// Pequeña pausa entre páginas
		time.Sleep(1 * time.Second)
		pageNum++
	}

	c.Wait()

	fmt.Printf("\n✅ Finalizado. %d artículos extraídos de El Colombiano.\n", articleCount)
	return articles
}
