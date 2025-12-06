package sites

import (
	"context"
	"crawler/db"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

func CrawlElEspectador(keyword string) []Article {
	var articles []Article
	visited := make(map[string]bool)

	// Límite y contador similar a `elcolombiano.go`
	maxArticles := 300
	articleCount := 0

	checkLimit := func() bool {
		return articleCount >= maxArticles
	}

	searchURL := "https://www.elespectador.com/buscador/" + strings.ReplaceAll(keyword, " ", "%20")
	fmt.Println("Iniciando búsqueda en:", searchURL)

	c := colly.NewCollector(
		colly.AllowedDomains("www.elespectador.com", "elespectador.com"),
		colly.UserAgent("Mozilla/5.0"),
	)

	c.Limit(&colly.LimitRule{
		DomainGlob:  "*elespectador.*",
		Parallelism: 2,
		RandomDelay: 2 * time.Second,
	})

	// Handler específico para contenedores de resultados de búsqueda
	c.OnHTML("section.results a, div.search-results a, div.result a, div.list a, ul.search-results a, .search-list a, .search-results-list a, .buscador a, .searchCard a, .card a", func(e *colly.HTMLElement) {
		href := e.Attr("href")
		if href == "" || strings.HasPrefix(href, "#") {
			return
		}

		abs := e.Request.AbsoluteURL(href)
		if abs == "" {
			return
		}

		fmt.Println("[search-anchor] encontrado:", abs)

		// Evitar la home o páginas de tags
		if abs == "https://www.elespectador.com/" || strings.Contains(abs, "/tags/") {
			fmt.Println("[search-anchor] ignorado (tag/home):", abs)
			return
		}

		// Visitar sólo si parece noticia
		sections := []string{"/colombia/", "/mundo/", "/economia/", "/salud/", "/medio-ambiente/", "/opinion/", "/bogota/", "/nacional/", "/internacional/", "/tecnologia/", "/deportes/"}
		isNews := false
		for _, s := range sections {
			if strings.Contains(abs, s) {
				isNews = true
				break
			}
		}
		if !isNews {
			fmt.Println("[search-anchor] ignorado (no sección de noticia):", abs)
			return
		}

		if visited[abs] {
			return
		}
		visited[abs] = true
		fmt.Println("Visitando artículo desde buscador:", abs)
		e.Request.Visit(abs)
	})

	// Extraer enlaces embebidos en el script de Fusion (cuando el sitio renderiza resultados con JS)
	c.OnHTML("script", func(e *colly.HTMLElement) {
		if checkLimit() {
			return
		}
		text := e.Text
		if !strings.Contains(text, "Fusion.contentCache") {
			return
		}

		// Buscar todas las occurrences de "canonical_url":"/ruta/..."
		re := regexp.MustCompile(`"canonical_url"\s*:\s*"([^"]+)"`)
		matches := re.FindAllStringSubmatch(text, -1)
		for _, m := range matches {
			if checkLimit() {
				break
			}
			if len(m) < 2 {
				continue
			}
			path := m[1]
			abs := e.Request.AbsoluteURL(path)
			if abs == "" {
				continue
			}
			if visited[abs] {
				continue
			}
			visited[abs] = true
			fmt.Println("[fusion-script] visitando:", abs)
			e.Request.Visit(abs)
		}
	})

	// Capturar enlaces desde la página de búsqueda únicamente
	c.OnHTML("a", func(e *colly.HTMLElement) {
		if checkLimit() {
			return
		}
		// Solo procesar enlaces cuando estamos en la página de buscador
		if !strings.Contains(e.Request.URL.String(), "/buscador") {
			return
		}

		href := e.Attr("href")
		if href == "" || strings.HasPrefix(href, "#") {
			return
		}

		// Evitar recursos y enlaces de búsqueda/AMP
		lower := strings.ToLower(href)
		if strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "javascript:") {
			return
		}
		if strings.Contains(lower, "buscador") || strings.Contains(lower, "amp") {
			return
		}
		if strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".pdf") {
			return
		}

		// Construir URL absoluta
		abs := e.Request.AbsoluteURL(href)
		if abs == "" {
			return
		}

		// Asegurar que sea del dominio de El Espectador
		if !strings.Contains(abs, "elespectador.com") {
			return
		}

		// Evitar páginas de tags, categorías demasiado amplias o la home
		if strings.Contains(abs, "/tags/") || abs == "https://www.elespectador.com/" {
			return
		}

		// Validar por secciones que suelen contener noticias
		sections := []string{"/colombia/", "/mundo/", "/economia/", "/salud/", "/medio-ambiente/", "/opinion/", "/bogota/", "/nacional/", "/internacional/", "/tecnologia/", "/deportes/"}
		isNews := false
		for _, s := range sections {
			if strings.Contains(abs, s) {
				isNews = true
				break
			}
		}
		if !isNews {
			return
		}

		if visited[abs] {
			return
		}

		visited[abs] = true
		fmt.Println("Visitando artículo:", abs)
		e.Request.Visit(abs)
	})

	// Extraer datos del artículo
	c.OnHTML("body", func(e *colly.HTMLElement) {
		if checkLimit() {
			return
		}
		title := strings.TrimSpace(e.DOM.Find("h1").First().Text())
		if title == "" {
			return
		}

		// Fecha
		dateSelectors := []string{
			"time[datetime]",
			"span.Date",
		}
		date := ""
		for _, sel := range dateSelectors {
			node := e.DOM.Find(sel).First()
			if dt, ok := node.Attr("datetime"); ok && dt != "" {
				date = dt
				break
			}
			if t := strings.TrimSpace(node.Text()); t != "" {
				date = t
				break
			}
		}

		// Cuerpo de texto: intentar múltiples selectores comunes
		var text strings.Builder
		bodySelectors := []string{
			".Article-Body p",
			".article__body p",
			".content__body p",
			".contenido p",
			"article p",
			"div[itemprop='articleBody'] p",
		}
		for _, sel := range bodySelectors {
			e.DOM.Find(sel).Each(func(_ int, s *goquery.Selection) {
				t := strings.TrimSpace(s.Text())
				if t != "" {
					text.WriteString(t + "\n")
				}
			})
			if text.Len() > 0 {
				break
			}
		}

		if text.Len() == 0 {
			return
		}

		// Relevancia por keyword (verificar si el título o cuerpo contienen alguna palabra clave)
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
			Source: "El Espectador",
		}

		fmt.Println("Extraído:", title)
		articleCount++
		articles = append(articles, article)

		// Guardar en MongoDB
		coll := db.GetCollection("articles")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := coll.InsertOne(ctx, article)
		if err != nil {
			fmt.Println("Error guardando en MongoDB:", err)
		} else {
			fmt.Printf("Guardado en MongoDB (%d/%d)\n", articleCount, maxArticles)
		}
	})

	c.OnRequest(func(r *colly.Request) {
		fmt.Println("Visitando:", r.URL.String())
	})

	c.Visit(searchURL)

	return articles
}
