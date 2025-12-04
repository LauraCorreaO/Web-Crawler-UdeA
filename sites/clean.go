package sites

import (
	"context"
	"crawler/db"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type CleanedArticle struct {
	Title          string    `bson:"title"`
	Text           string    `bson:"text"`
	Date           string    `bson:"date"`
	DateNormalized time.Time `bson:"date_normalized"`
	URL            string    `bson:"url"`
	Source         string    `bson:"source"`
	Language       string    `bson:"language"`
	ContentHash    string    `bson:"content_hash"`
	CleanedAt      time.Time `bson:"cleaned_at"`
}

func CleanArticle(article Article) (CleanedArticle, error) {
	cleaned := CleanedArticle{
		Date:      article.Date,
		URL:       article.URL,
		Source:    article.Source,
		CleanedAt: time.Now(),
		Language:  "unknown",
	}

	cleaned.Title = cleanText(article.Title)

	cleaned.Text = cleanText(article.Text)

	cleaned.DateNormalized = normalizeDate(article.Date)

	cleaned.Language = detectLanguage(cleaned.Title + " " + cleaned.Text)

	cleaned.ContentHash = generateContentHash(article.URL)

	return cleaned, nil
}

func cleanText(text string) string {
	if text == "" {
		return ""
	}

	text = normalizeUTF8(text)

	text = removeHTMLTags(text)

	text = removeURLs(text)

	text = removeSocialMediaMentions(text)

	text = removeAdText(text)

	text = removeControlCharacters(text)
	text = normalizeWhitespace(text)

	text = normalizeLineBreaks(text)

	return strings.TrimSpace(text)
}

func normalizeUTF8(text string) string {
	if !utf8.ValidString(text) {

		var result strings.Builder
		for _, r := range text {
			if r == utf8.RuneError {
				result.WriteRune(' ')
			} else {
				result.WriteRune(r)
			}
		}
		text = result.String()
	}

	var normalized strings.Builder
	for _, r := range text {
		if unicode.IsSpace(r) {
			normalized.WriteRune(' ')
		} else if unicode.IsPrint(r) {
			normalized.WriteRune(r)
		}

	}

	return normalized.String()
}

func removeHTMLTags(text string) string {
	htmlTagRegex := regexp.MustCompile(`<[^>]*>`)
	return htmlTagRegex.ReplaceAllString(text, "")
}

func removeURLs(text string) string {
	urlRegex := regexp.MustCompile(`https?://[^\s]+`)
	text = urlRegex.ReplaceAllString(text, "")

	urlRegex2 := regexp.MustCompile(`www\.[^\s]+`)
	text = urlRegex2.ReplaceAllString(text, "")

	return text
}

func removeSocialMediaMentions(text string) string {
	socialPatterns := []string{
		"Facebook", "facebook", "@facebook",
		"Twitter", "twitter", "@twitter",
		"Instagram", "instagram", "@instagram",
		"LinkedIn", "linkedin", "@linkedin",
		"Youtube", "youtube", "@youtube",
		"TikTok", "tiktok", "@tiktok",
		"Síguenos en", "síguenos en", "Síguenos",
		"Seguir a", "seguir a",
		"Compartir en", "compartir en",
		"Tweet", "tweet",
		"Retweet", "retweet",
		"Me gusta", "me gusta",
		"Compartir", "compartir",
	}

	for _, pattern := range socialPatterns {
		text = strings.ReplaceAll(text, pattern, "")
	}

	// Remover menciones de usuario (ej: @usuario)
	mentionRegex := regexp.MustCompile(`@\w+`)
	text = mentionRegex.ReplaceAllString(text, "")

	// Remover hashtags
	hashtagRegex := regexp.MustCompile(`#\w+`)
	text = hashtagRegex.ReplaceAllString(text, "")

	return text
}

// removeAdText elimina texto común de anuncios y publicidad
func removeAdText(text string) string {
	adPatterns := []string{
		"Publicidad",
		"publicidad",
		"Anuncio",
		"anuncio",
		"Patrocinado",
		"patrocinado",
		"Suscríbete",
		"suscríbete",
		"Suscripción",
		"suscripción",
		"Regístrate",
		"regístrate",
		"Lee más",
		"lee más",
		"Leer más",
		"leer más",
		"Continuar leyendo",
		"continuar leyendo",
		"Ver más",
		"ver más",
		"Haz clic aquí",
		"haz clic aquí",
		"Click aquí",
		"click aquí",
	}

	for _, pattern := range adPatterns {
		text = strings.ReplaceAll(text, pattern, "")
	}

	return text
}

// removeControlCharacters elimina caracteres de control
func removeControlCharacters(text string) string {
	var result strings.Builder
	for _, r := range text {
		if unicode.IsPrint(r) || unicode.IsSpace(r) {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// normalizeWhitespace normaliza espacios múltiples a uno solo
func normalizeWhitespace(text string) string {
	spaceRegex := regexp.MustCompile(`\s+`)
	return spaceRegex.ReplaceAllString(text, " ")
}

// normalizeLineBreaks normaliza saltos de línea excesivos
func normalizeLineBreaks(text string) string {
	// Remover más de 2 saltos de línea consecutivos
	lineBreakRegex := regexp.MustCompile(`\n\s*\n\s*\n+`)
	text = lineBreakRegex.ReplaceAllString(text, "\n\n")
	return text
}

// normalizeDate parsea y normaliza la fecha a formato ISO 8601
func normalizeDate(dateStr string) time.Time {
	if dateStr == "" {
		return time.Now()
	}

	// Lista de formatos de fecha comunes en periódicos colombianos
	dateFormats := []string{
		time.RFC3339,           // "2006-01-02T15:04:05Z07:00"
		time.RFC3339Nano,       // "2006-01-02T15:04:05.999999999Z07:00"
		"2006-01-02T15:04:05Z", // ISO 8601 sin timezone
		"2006-01-02 15:04:05",  // Formato común
		"2006-01-02",           // Solo fecha
		"02/01/2006",           // DD/MM/YYYY
		"02-01-2006",           // DD-MM-YYYY
		"01/02/2006",           // MM/DD/YYYY (formato americano)
		"2006/01/02",           // YYYY/MM/DD
		"02 de enero de 2006",  // Formato en español
		"2 de enero de 2006",   // Sin cero inicial
		"02 de Enero de 2006",  // Con mayúscula
		"02 enero 2006",        // Sin "de"
		"02 ene 2006",          // Mes abreviado
		"02 ene. 2006",         // Mes abreviado con punto
	}

	// Intentar parsear con cada formato
	for _, format := range dateFormats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t
		}
	}

	// Si tiene formato "DD de MMMM de YYYY" más específico
	spanishMonthRegex := regexp.MustCompile(`(\d{1,2})\s+de\s+(\w+)\s+de\s+(\d{4})`)
	if matches := spanishMonthRegex.FindStringSubmatch(dateStr); len(matches) == 4 {
		day := matches[1]
		monthStr := strings.ToLower(matches[2])
		year := matches[3]

		months := map[string]string{
			"enero":      "01",
			"febrero":    "02",
			"marzo":      "03",
			"abril":      "04",
			"mayo":       "05",
			"junio":      "06",
			"julio":      "07",
			"agosto":     "08",
			"septiembre": "09",
			"octubre":    "10",
			"noviembre":  "11",
			"diciembre":  "12",
		}

		if month, ok := months[monthStr]; ok {
			dateStr := fmt.Sprintf("%s-%s-%s", year, month, day)
			if len(day) == 1 {
				dateStr = fmt.Sprintf("%s-%s-0%s", year, month, day)
			}
			if t, err := time.Parse("2006-01-02", dateStr); err == nil {
				return t
			}
		}
	}

	// Si no se puede parsear, retornar fecha actual
	return time.Now()
}

// detectLanguage detecta el idioma del texto basado en palabras comunes
func detectLanguage(text string) string {
	text = strings.ToLower(text)

	spanishWords := []string{
		"el", "la", "los", "las", "de", "del", "que", "y", "en", "un", "una", "es", "son",
		"con", "por", "para", "como", "más", "muy", "también", "pero", "o", "si", "no",
		"fue", "son", "han", "ser", "tener", "hacer", "estar", "poder", "decir", "ir",
		"ver", "dar", "saber", "querer", "llegar", "pasar", "deber", "poner", "parecer",
		"quedar", "hablar", "llevar", "dejar", "seguir", "encontrar", "llamar", "venir",
		"pensar", "salir", "volver", "tomar", "conocer", "vivir", "sentir", "tratar",
		"mirar", "contar", "empezar", "esperar", "buscar", "existir", "entrar", "trabajar",
		"escribir", "perder", "producir", "ocurrir", "entender", "pedir", "recibir",
		"recordar", "terminar", "permitir", "aparecer", "conseguir", "comenzar", "servir",
		"sacar", "necesitar", "mantener", "resultar", "leer", "caer", "cambiar", "presentar",
		"crear", "abrir", "considerar", "oír", "acabar", "convertir", "ganar", "formar",
		"traer", "partir", "morir", "aceptar", "realizar", "suponer", "comprender", "lograr",
		"explicar", "preguntar", "tocar", "reconocer", "estudiar", "alcanzar", "nacer",
		"dirigir", "correr", "utilizar", "pagar", "ayudar", "gustar", "jugar", "escuchar",
		"cumplir", "ofrecer", "descubrir", "levantar", "intentar", "usar", "decidir",
		"aplicar", "conseguir", "obtener", "mostrar", "contar", "continuar", "sufrir",
		"defender", "proponer", "demostrar", "faltar", "actuar", "lograr", "comprar",
		"recoger", "empezar", "repetir", "arreglar", "firmar", "intentar", "observar",
	}

	englishWords := []string{
		"the", "be", "to", "of", "and", "a", "in", "that", "have", "i", "it", "for", "not",
		"on", "with", "he", "as", "you", "do", "at", "this", "but", "his", "by", "from",
		"they", "we", "say", "her", "she", "or", "an", "will", "my", "one", "all", "would",
		"there", "their", "what", "so", "up", "out", "if", "about", "who", "get", "which",
		"go", "me", "when", "make", "can", "like", "time", "no", "just", "him", "know",
		"take", "people", "into", "year", "your", "good", "some", "could", "them", "see",
		"other", "than", "then", "now", "look", "only", "come", "its", "over", "think",
		"also", "back", "after", "use", "two", "how", "our", "work", "first", "well",
		"way", "even", "new", "want", "because", "any", "these", "give", "day", "most",
		"us", "is", "are", "was", "were", "been", "being", "has", "had", "does", "did",
		"doing", "shall", "should", "will", "would", "may", "might", "must", "can", "could",
	}

	spanishCount := 0
	englishCount := 0

	words := strings.Fields(text)
	for _, word := range words {
		for _, sw := range spanishWords {
			if word == sw {
				spanishCount++
				break
			}
		}
		for _, ew := range englishWords {
			if word == ew {
				englishCount++
				break
			}
		}
	}

	if spanishCount > 5 && spanishCount > englishCount*2 {
		return "es"
	}
	if englishCount > 5 && englishCount > spanishCount*2 {
		return "en"
	}

	return "es"
}

func generateContentHash(url string) string {
	hash := sha256.Sum256([]byte(url))
	return hex.EncodeToString(hash[:])
}

func isDuplicate(contentHash string) (bool, error) {
	collection := db.GetCollection("raw_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var result CleanedArticle
	err := collection.FindOne(ctx, bson.M{"content_hash": contentHash}).Decode(&result)

	if err == mongo.ErrNoDocuments {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return true, nil
}

func SaveCleanedArticle(article CleanedArticle) error {
	isDup, err := isDuplicate(article.ContentHash)
	if err != nil {
		return fmt.Errorf("error verificando duplicados: %w", err)
	}
	if isDup {
		return fmt.Errorf("artículo duplicado (hash: %s)", article.ContentHash)
	}

	collection := db.GetCollection("raw_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = collection.InsertOne(ctx, article)
	if err != nil {
		return fmt.Errorf("error guardando artículo limpiado: %w", err)
	}

	return nil
}

func CleanAllArticles() (int, int, error) {
	collection := db.GetCollection("articles")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return 0, 0, fmt.Errorf("error obteniendo artículos: %w", err)
	}
	defer cursor.Close(ctx)

	cleaned := 0
	duplicates := 0
	errors := 0

	for cursor.Next(ctx) {
		var article Article
		if err := cursor.Decode(&article); err != nil {
			fmt.Printf("Error decodificando artículo: %v\n", err)
			errors++
			continue
		}

		cleanedArticle, err := CleanArticle(article)
		if err != nil {
			fmt.Printf("Error limpiando artículo: %v\n", err)
			errors++
			continue
		}

		err = SaveCleanedArticle(cleanedArticle)
		if err != nil {
			if strings.Contains(err.Error(), "duplicado") {
				duplicates++
			} else {
				fmt.Printf("Error guardando artículo limpio: %v\n", err)
				errors++
			}
		} else {
			cleaned++
		}
	}

	if err := cursor.Err(); err != nil {
		return cleaned, duplicates, fmt.Errorf("error iterando artículos: %w", err)
	}

	return cleaned, duplicates, nil
}
