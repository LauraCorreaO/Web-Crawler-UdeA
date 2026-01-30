package cleaner

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"crawler/pkg/ai"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// CleanerService maneja la lógica de limpieza de artículos
type CleanerService struct {
	articleRepo        repository.ArticleRepository
	cleanedArticleRepo repository.CleanedArticleRepository
	bartClient         *ai.BARTClient // Cliente BART opcional para clasificación de temas
	logger             Logger
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// CleanResult contiene el resultado de un proceso de limpieza
type CleanResult struct {
	TotalProcessed int
	TotalCleaned   int
	Duplicates     int
	Errors         []error
	Duration       time.Duration
}

// NewCleanerService crea una nueva instancia del servicio de limpieza
func NewCleanerService(
	articleRepo repository.ArticleRepository,
	cleanedArticleRepo repository.CleanedArticleRepository,
	bartClient *ai.BARTClient, // Cliente BART opcional (puede ser nil)
	logger Logger,
) *CleanerService {
	return &CleanerService{
		articleRepo:        articleRepo,
		cleanedArticleRepo: cleanedArticleRepo,
		bartClient:         bartClient,
		logger:             logger,
	}
}

// CleanArticle limpia un artículo individual
func (s *CleanerService) CleanArticle(ctx context.Context, article *domain.Article) (*domain.CleanedArticle, error) {
	if article == nil {
		return nil, fmt.Errorf("artículo no puede ser nil")
	}

	cleaned := &domain.CleanedArticle{
		Date:      article.Date,
		URL:       article.URL,
		Source:    s.normalizeSource(article.Source, article.URL),
		CleanedAt: time.Now(),
		Language:  "unknown",
	}

	// Limpiar título y texto
	cleaned.Title = s.cleanText(article.Title)
	cleaned.Text = s.cleanText(article.Text)

	// Normalizar fecha
	cleaned.DateNormalized = s.normalizeDate(article.Date)

	// Detectar idioma
	cleaned.Language = s.detectLanguage(cleaned.Title + " " + cleaned.Text)

	// Clasificar tema del artículo
	cleaned.Tema = s.classifyTheme(cleaned.Title, cleaned.Text)

	// Generar hash de contenido
	cleaned.ContentHash = s.generateContentHash(article.URL, cleaned.Title, cleaned.Text)

	if !cleaned.IsValid() {
		return nil, fmt.Errorf("artículo limpiado no es válido")
	}

	return cleaned, nil
}

// CleanAllArticles procesa y limpia todos los artículos de la colección original
func (s *CleanerService) CleanAllArticles(ctx context.Context) (*CleanResult, error) {
	return s.CleanBySource(ctx, "")
}

// CleanBySource procesa y limpia artículos de un periódico específico
// Si source está vacío, procesa todos los artículos
func (s *CleanerService) CleanBySource(ctx context.Context, source string) (*CleanResult, error) {
	startTime := time.Now()
	result := &CleanResult{
		Errors: []error{},
	}

	// Obtener artículos filtrados por source
	var articles []*domain.Article
	var err error
	if source != "" {
		articles, err = s.articleRepo.FindBySource(ctx, source, 10000)
		s.logger.Info("Iniciando limpieza de artículos", "source", source, "total", len(articles))
	} else {
		articles, err = s.articleRepo.GetAll(ctx, 10000, 0)
		s.logger.Info("Iniciando limpieza de artículos", "total", len(articles))
	}

	if err != nil {
		return nil, fmt.Errorf("error obteniendo artículos: %w", err)
	}

	for _, article := range articles {
		result.TotalProcessed++

		if article == nil {
			s.logger.Error("Artículo es nil", nil)
			result.Errors = append(result.Errors, fmt.Errorf("artículo es nil"))
			continue
		}

		// Crear objeto cleaned con limpieza básica (sin clasificación todavía)
		cleaned := &domain.CleanedArticle{
			Date:      article.Date,
			URL:       article.URL,
			Source:    s.normalizeSource(article.Source, article.URL),
			CleanedAt: time.Now(),
			Language:  "unknown",
		}

		// Limpiar título y texto
		cleaned.Title = s.cleanText(article.Title)
		cleaned.Text = s.cleanText(article.Text)

		// Normalizar fecha
		cleaned.DateNormalized = s.normalizeDate(article.Date)

		// Detectar idioma
		cleaned.Language = s.detectLanguage(cleaned.Title + " " + cleaned.Text)

		// Generar hash de contenido ANTES de clasificar
		cleaned.ContentHash = s.generateContentHash(article.URL, cleaned.Title, cleaned.Text)

		// Verificar si ya existe ANTES de clasificar con BART
		// Usar un contexto separado con timeout propio para evitar que falle si el contexto padre está cerca de expirar
		dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
		exists, err := s.cleanedArticleRepo.ExistsByHash(dbCtx, cleaned.ContentHash)
		dbCancel()

		if err != nil {
			s.logger.Error("Error verificando duplicado", err, "hash", cleaned.ContentHash)
			result.Errors = append(result.Errors, fmt.Errorf("error verificando duplicado: %w", err))
			continue
		}

		if exists {
			result.Duplicates++
			s.logger.Debug("Artículo duplicado omitido (antes de clasificación)", "hash", cleaned.ContentHash, "url", article.URL)
			continue
		}

		// Solo clasificar con BART si NO es duplicado
		cleaned.Tema = s.classifyTheme(cleaned.Title, cleaned.Text)

		// Validar artículo limpiado
		if !cleaned.IsValid() {
			s.logger.Error("Artículo limpiado no es válido", nil, "url", article.URL)
			result.Errors = append(result.Errors, fmt.Errorf("artículo limpiado no es válido: %s", article.URL))
			continue
		}

		// Guardar artículo limpiado
		// Usar un contexto separado con timeout propio para la operación de guardado
		saveCtx, saveCancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = s.cleanedArticleRepo.Save(saveCtx, cleaned)
		saveCancel()

		if err != nil {
			s.logger.Error("Error guardando artículo limpiado", err, "url", cleaned.URL)
			result.Errors = append(result.Errors, fmt.Errorf("error guardando %s: %w", cleaned.URL, err))
			continue
		}

		result.TotalCleaned++

		if result.TotalCleaned%10 == 0 {
			s.logger.Info("Progreso de limpieza",
				"processed", result.TotalProcessed,
				"cleaned", result.TotalCleaned,
				"duplicates", result.Duplicates)
		}
	}

	result.Duration = time.Since(startTime)
	s.logger.Info("Limpieza completada",
		"processed", result.TotalProcessed,
		"cleaned", result.TotalCleaned,
		"duplicates", result.Duplicates,
		"errors", len(result.Errors),
		"duration", result.Duration)

	return result, nil
}

// cleanText aplica todas las transformaciones de limpieza al texto
func (s *CleanerService) cleanText(text string) string {
	if text == "" {
		return ""
	}

	text = s.normalizeUTF8(text)
	text = s.removeHTMLTags(text)
	text = s.removeURLs(text)
	text = s.removeSocialMediaMentions(text)
	text = s.removeAdText(text)
	text = s.removeControlCharacters(text)
	text = s.normalizeWhitespace(text)
	text = s.normalizeLineBreaks(text)

	return strings.TrimSpace(text)
}

// normalizeUTF8 normaliza caracteres UTF-8 inválidos
func (s *CleanerService) normalizeUTF8(text string) string {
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

// removeHTMLTags elimina todas las etiquetas HTML
func (s *CleanerService) removeHTMLTags(text string) string {
	htmlTagRegex := regexp.MustCompile(`<[^>]*>`)
	return htmlTagRegex.ReplaceAllString(text, "")
}

// removeURLs elimina URLs del texto
func (s *CleanerService) removeURLs(text string) string {
	urlRegex := regexp.MustCompile(`https?://[^\s]+`)
	text = urlRegex.ReplaceAllString(text, "")

	urlRegex2 := regexp.MustCompile(`www\.[^\s]+`)
	text = urlRegex2.ReplaceAllString(text, "")

	return text
}

// removeSocialMediaMentions elimina menciones de redes sociales
func (s *CleanerService) removeSocialMediaMentions(text string) string {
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
		"Comentar", "comentar",
		"Comentarios", "comentarios",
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

// removeAdText elimina texto común de anuncios, publicidad y elementos de UI web
func (s *CleanerService) removeAdText(text string) string {
	adPatterns := []string{
		// Publicidad y suscripciones
		"Publicidad", "publicidad",
		"Anuncio", "anuncio",
		"Patrocinado", "patrocinado",
		"Suscríbete", "suscríbete",
		"Suscripción", "suscripción",
		"Regístrate", "regístrate",
		"Ingrese o regístrese acá para guardar los artículos en su zona de usuario y leerlos cuando quiera",
		"Ingrese o regístrese",
		"Lee más", "lee más",
		"Leer más", "leer más",
		"Continuar leyendo", "continuar leyendo",
		"Ver más", "ver más",
		"Haz clic aquí", "haz clic aquí",
		"Click aquí", "click aquí",
		// Botones y acciones de UI
		"Guardar", "guardar",
		"Reportar", "reportar",
		"Resumen", "resumen",
		"Cerrar", "cerrar",
		"Escuchar", "escuchar",
		"La url ha sido copiada en el portapapeles",
		"Este resumen fue construido con ayuda de IA",
		"Este resumen fue generado con ayuda de IA",
		"Este fue construido con ayuda de IA.",
		"Sigue toda la información de",
		"o en nuestra newsletter semanal",
		"en nuestra newsletter",
	}

	for _, pattern := range adPatterns {
		text = strings.ReplaceAll(text, pattern, "")
	}

	// Remover patrones de tiempo de audio/video (ej: "00:00" o "1X")
	timeRegex := regexp.MustCompile(`\d{2}:\d{2}\d{2}:\d{2}\d+X`)
	text = timeRegex.ReplaceAllString(text, "")

	return text
}

// removeControlCharacters elimina caracteres de control
func (s *CleanerService) removeControlCharacters(text string) string {
	var result strings.Builder
	for _, r := range text {
		if unicode.IsPrint(r) || unicode.IsSpace(r) {
			result.WriteRune(r)
		}
	}
	return result.String()
}

// normalizeWhitespace normaliza espacios múltiples a uno solo
func (s *CleanerService) normalizeWhitespace(text string) string {
	spaceRegex := regexp.MustCompile(`\s+`)
	return spaceRegex.ReplaceAllString(text, " ")
}

// normalizeLineBreaks normaliza saltos de línea excesivos
func (s *CleanerService) normalizeLineBreaks(text string) string {
	// Remover más de 2 saltos de línea consecutivos
	lineBreakRegex := regexp.MustCompile(`\n\s*\n\s*\n+`)
	return lineBreakRegex.ReplaceAllString(text, "\n\n")
}

// normalizeDate parsea y normaliza la fecha a formato ISO 8601
func (s *CleanerService) normalizeDate(dateStr string) time.Time {
	if dateStr == "" {
		return time.Now()
	}

	// Normalizar el string: remover espacios extra, días de la semana, etc.
	dateStr = s.normalizeDateString(dateStr)

	// Lista de formatos de fecha comunes en periódicos colombianos
	dateFormats := []string{
		time.RFC3339,           // "2006-01-02T15:04:05Z07:00"
		time.RFC3339Nano,       // "2006-01-02T15:04:05.999999999Z07:00"
		"2006-01-02T15:04:05Z", // ISO 8601 sin timezone
		"2006-01-02 15:04:05",  // Formato común
		"2006-01-02",           // Solo fecha
		"02/01/2006",           // DD/MM/YYYY
		"02-01-2006",           // DD-MM-YYYY
		"02.01.2006",           // DD.MM.YYYY
		"01/02/2006",           // MM/DD/YYYY (formato americano)
		"2006/01/02",           // YYYY/MM/DD
		"02/01/2006 15:04",     // DD/MM/YYYY HH:MM
		"02.01.2006 15:04",     // DD.MM.YYYY HH:MM
		"02 de enero de 2006",  // Formato en español
		"2 de enero de 2006",   // Sin cero inicial
		"02 de Enero de 2006",  // Con mayúscula
		"02 enero 2006",        // Sin "de"
		"02 ene 2006",          // Mes abreviado
		"02 ene. 2006",         // Mes abreviado con punto
		"02/01/2006 15:04:05",  // DD/MM/YYYY HH:MM:SS
	}

	// Intentar parsear con cada formato
	for _, format := range dateFormats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t
		}
	}

	// Intentar parsear con formatos que incluyen hora y AM/PM
	if t := s.parseDateWithTime(dateStr); !t.IsZero() {
		return t
	}

	// Formato "DD de MMMM de YYYY" (con o sin día de la semana, con o sin hora)
	spanishMonthRegex := regexp.MustCompile(`(\d{1,2})\s+de\s+(\w+)\s+de\s+(\d{4})`)
	if matches := spanishMonthRegex.FindStringSubmatch(dateStr); len(matches) == 4 {
		day := matches[1]
		monthStr := strings.ToLower(matches[2])
		year := matches[3]

		months := map[string]string{
			"enero": "01", "febrero": "02", "marzo": "03", "abril": "04",
			"mayo": "05", "junio": "06", "julio": "07", "agosto": "08",
			"septiembre": "09", "octubre": "10", "noviembre": "11", "diciembre": "12",
		}

		if month, ok := months[monthStr]; ok {
			dateStrNormalized := fmt.Sprintf("%s-%s-%s", year, month, day)
			if len(day) == 1 {
				dateStrNormalized = fmt.Sprintf("%s-%s-0%s", year, month, day)
			}
			if t, err := time.Parse("2006-01-02", dateStrNormalized); err == nil {
				return t
			}
		}
	}

	// Formato "MMM DD, YYYY" o "DD MMM, YYYY" (mes abreviado en inglés o español)
	if t := s.parseDateWithAbbreviatedMonth(dateStr); !t.IsZero() {
		return t
	}

	// Si no se puede parsear, retornar fecha actual
	return time.Now()
}

// normalizeDateString limpia y normaliza el string de fecha antes de parsear
func (s *CleanerService) normalizeDateString(dateStr string) string {
	// Remover días de la semana al inicio
	daysOfWeek := []string{
		"lunes,", "martes,", "miércoles,", "miercoles,", "jueves,", "viernes,", "sábado,", "sabado,", "domingo,",
		"Lunes,", "Martes,", "Miércoles,", "Miercoles,", "Jueves,", "Viernes,", "Sábado,", "Sabado,", "Domingo,",
	}
	for _, day := range daysOfWeek {
		if strings.HasPrefix(dateStr, day) {
			dateStr = strings.TrimPrefix(dateStr, day)
			dateStr = strings.TrimSpace(dateStr)
		}
	}

	// Remover timezones comunes (COT, GMT, etc.)
	timezoneRegex := regexp.MustCompile(`\s+(COT|GMT|UTC|EST|PST)[\s-]?`)
	dateStr = timezoneRegex.ReplaceAllString(dateStr, " ")

	// Remover "h" antes de timezone (ej: "4:38 h COT")
	hRegex := regexp.MustCompile(`\s+h\s+`)
	dateStr = hRegex.ReplaceAllString(dateStr, " ")

	// Normalizar espacios múltiples
	spaceRegex := regexp.MustCompile(`\s+`)
	dateStr = spaceRegex.ReplaceAllString(dateStr, " ")

	// Normalizar espacios alrededor de guiones y barras
	dateStr = strings.ReplaceAll(dateStr, " / ", "/")
	dateStr = strings.ReplaceAll(dateStr, "/ ", "/")
	dateStr = strings.ReplaceAll(dateStr, " /", "/")
	dateStr = strings.ReplaceAll(dateStr, " - ", "-")
	dateStr = strings.ReplaceAll(dateStr, "- ", "-")
	dateStr = strings.ReplaceAll(dateStr, " -", "-")

	// Normalizar espacios alrededor de puntos
	dateStr = regexp.MustCompile(`\s*\.\s*`).ReplaceAllString(dateStr, ".")
	// Pero mantener espacios después de punto si es abreviatura de mes (ej: "ene. 15")
	dateStr = regexp.MustCompile(`(ene|feb|mar|abr|may|jun|jul|ago|sep|oct|nov|dic)\.\s+`).ReplaceAllStringFunc(dateStr, func(match string) string {
		return strings.ReplaceAll(match, ". ", ".")
	})

	return strings.TrimSpace(dateStr)
}

// parseDateWithTime intenta parsear fechas que incluyen hora con AM/PM
func (s *CleanerService) parseDateWithTime(dateStr string) time.Time {
	// Normalizar AM/PM
	normalized := strings.ToLower(dateStr)
	normalized = strings.ReplaceAll(normalized, "a. m.", "am")
	normalized = strings.ReplaceAll(normalized, "p. m.", "pm")
	normalized = strings.ReplaceAll(normalized, "a.m.", "am")
	normalized = strings.ReplaceAll(normalized, "p.m.", "pm")
	normalized = strings.ReplaceAll(normalized, " am", "am")
	normalized = strings.ReplaceAll(normalized, " pm", "pm")

	// Formatos con hora AM/PM
	formatsWithTime := []string{
		"02/01/2006 - 15:04", // DD/MM/YYYY - HH:MM
		"02/01/2006 15:04",   // DD/MM/YYYY HH:MM
		"02.01.2006 15:04",   // DD.MM.YYYY HH:MM
		"2/1/2006 3:04pm",    // D/M/YYYY H:MMpm
		"02/01/2006 03:04pm", // DD/MM/YYYY HH:MMpm
		"02/01/2006 15:04pm", // DD/MM/YYYY HH:MMpm (24h + pm)
		"01/02/2006 3:04pm",  // MM/DD/YYYY H:MMpm
		"01/02/2006 03:04pm", // MM/DD/YYYY HH:MMpm
	}

	for _, format := range formatsWithTime {
		if t, err := time.Parse(format, normalized); err == nil {
			return t
		}
	}

	// Formato "DD de MMMM de YYYY, H:MM a.m./p.m."
	spanishDateWithTimeRegex := regexp.MustCompile(`(\d{1,2})\s+de\s+(\w+)\s+de\s+(\d{4}),\s+(\d{1,2}):(\d{2})\s+(am|pm)`)
	if matches := spanishDateWithTimeRegex.FindStringSubmatch(normalized); len(matches) == 7 {
		if t := s.parseSpanishDateWithTime(matches[1], matches[2], matches[3], matches[4], matches[5], matches[6]); !t.IsZero() {
			return t
		}
	}

	return time.Time{}
}

// parseDateWithAbbreviatedMonth parsea formatos como "ene 15, 2026" o "14 Ene, 2026"
func (s *CleanerService) parseDateWithAbbreviatedMonth(dateStr string) time.Time {
	// Meses abreviados en español
	spanishMonths := map[string]string{
		"ene": "01", "feb": "02", "mar": "03", "abr": "04", "may": "05", "jun": "06",
		"jul": "07", "ago": "08", "sep": "09", "oct": "10", "nov": "11", "dic": "12",
		"ene.": "01", "feb.": "02", "mar.": "03", "abr.": "04", "may.": "05", "jun.": "06",
		"jul.": "07", "ago.": "08", "sep.": "09", "oct.": "10", "nov.": "11", "dic.": "12",
	}

	// Formato "MMM DD, YYYY" (ej: "ene 15, 2026")
	monthFirstRegex := regexp.MustCompile(`(\w+\.?)\s+(\d{1,2}),\s+(\d{4})`)
	if matches := monthFirstRegex.FindStringSubmatch(strings.ToLower(dateStr)); len(matches) == 4 {
		monthAbbr := matches[1]
		day := matches[2]
		year := matches[3]

		if month, ok := spanishMonths[monthAbbr]; ok {
			if len(day) == 1 {
				day = "0" + day
			}
			dateStrNormalized := fmt.Sprintf("%s-%s-%s", year, month, day)
			if t, err := time.Parse("2006-01-02", dateStrNormalized); err == nil {
				return t
			}
		}
	}

	// Formato "DD MMM, YYYY" (ej: "14 Ene, 2026")
	dayFirstRegex := regexp.MustCompile(`(\d{1,2})\s+(\w+\.?),?\s+(\d{4})`)
	if matches := dayFirstRegex.FindStringSubmatch(strings.ToLower(dateStr)); len(matches) == 4 {
		day := matches[1]
		monthAbbr := matches[2]
		year := matches[3]

		if month, ok := spanishMonths[monthAbbr]; ok {
			if len(day) == 1 {
				day = "0" + day
			}
			dateStrNormalized := fmt.Sprintf("%s-%s-%s", year, month, day)
			if t, err := time.Parse("2006-01-02", dateStrNormalized); err == nil {
				return t
			}
		}
	}

	return time.Time{}
}

// parseSpanishDateWithTime parsea fecha en español con hora y AM/PM
func (s *CleanerService) parseSpanishDateWithTime(day, monthStr, year, hour, minute, ampm string) time.Time {
	months := map[string]string{
		"enero": "01", "febrero": "02", "marzo": "03", "abril": "04",
		"mayo": "05", "junio": "06", "julio": "07", "agosto": "08",
		"septiembre": "09", "octubre": "10", "noviembre": "11", "diciembre": "12",
	}

	monthStr = strings.ToLower(monthStr)
	month, ok := months[monthStr]
	if !ok {
		return time.Time{}
	}

	if len(day) == 1 {
		day = "0" + day
	}

	// Convertir hora a formato 24h
	h := 0
	fmt.Sscanf(hour, "%d", &h)
	if ampm == "pm" && h != 12 {
		h += 12
	} else if ampm == "am" && h == 12 {
		h = 0
	}

	dateStrNormalized := fmt.Sprintf("%s-%s-%s %02d:%s:00", year, month, day, h, minute)
	if t, err := time.Parse("2006-01-02 15:04:05", dateStrNormalized); err == nil {
		return t
	}

	return time.Time{}
}

// detectLanguage detecta el idioma del texto basado en palabras comunes
func (s *CleanerService) detectLanguage(text string) string {
	text = strings.ToLower(text)

	spanishWords := []string{
		"el", "la", "los", "las", "de", "del", "que", "y", "en", "un", "una", "es", "son",
		"con", "por", "para", "como", "más", "muy", "también", "pero", "o", "si", "no",
		"fue", "han", "ser", "tener", "hacer", "estar", "poder", "decir", "ir",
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

	return "es" // Default a español
}

// generateContentHash genera un hash único basado en el contenido
func (s *CleanerService) generateContentHash(url, title, text string) string {
	content := fmt.Sprintf("%s|%s|%s", url, title, text)
	hash := sha256.Sum256([]byte(content))
	return hex.EncodeToString(hash[:])
}

// normalizeSource normaliza y valida el campo source
// Si el source es una URL, extrae el nombre del portal del dominio
// Valida que el source sea uno de los nombres válidos de portales
func (s *CleanerService) normalizeSource(source, url string) string {
	// Nombres válidos de portales
	validSources := map[string]bool{
		"El Tiempo":     true,
		"El Colombiano": true,
		"El Espectador": true,
	}

	// Si el source ya es un nombre válido, retornarlo
	if validSources[source] {
		return source
	}

	// Mapeo de dominios a nombres de portales
	domainToSource := map[string]string{
		"eltiempo.com":         "El Tiempo",
		"www.eltiempo.com":     "El Tiempo",
		"elcolombiano.com":     "El Colombiano",
		"www.elcolombiano.com": "El Colombiano",
		"elespectador.com":     "El Espectador",
		"www.elespectador.com": "El Espectador",
	}

	// Si el source parece una URL, intentar extraer el dominio
	if strings.Contains(source, "http") || strings.Contains(source, "www.") || strings.Contains(source, ".com") {
		// Intentar extraer el dominio de la URL
		domain := s.extractDomain(source)
		if domain != "" {
			if portalName, ok := domainToSource[domain]; ok {
				return portalName
			}
		}
	}

	// Si tenemos una URL del artículo, intentar extraer el dominio de ahí
	if url != "" {
		domain := s.extractDomain(url)
		if domain != "" {
			if portalName, ok := domainToSource[domain]; ok {
				return portalName
			}
		}
	}

	// Si no se puede determinar, retornar el source original
	// (podría ser un nombre válido que no está en el mapa)
	return source
}

// extractDomain extrae el dominio de una URL
func (s *CleanerService) extractDomain(urlOrDomain string) string {
	// Remover protocolo si existe
	urlOrDomain = strings.TrimSpace(urlOrDomain)
	urlOrDomain = strings.TrimPrefix(urlOrDomain, "http://")
	urlOrDomain = strings.TrimPrefix(urlOrDomain, "https://")
	urlOrDomain = strings.TrimPrefix(urlOrDomain, "www.")

	// Remover path y query parameters
	if idx := strings.Index(urlOrDomain, "/"); idx != -1 {
		urlOrDomain = urlOrDomain[:idx]
	}
	if idx := strings.Index(urlOrDomain, "?"); idx != -1 {
		urlOrDomain = urlOrDomain[:idx]
	}

	// Remover puerto si existe
	if idx := strings.Index(urlOrDomain, ":"); idx != -1 {
		urlOrDomain = urlOrDomain[:idx]
	}

	// Convertir a minúsculas para comparación
	urlOrDomain = strings.ToLower(urlOrDomain)

	return urlOrDomain
}

// classifyTheme clasifica el tema del artículo
// Intenta usar BART con reintentos y espera incremental si el servicio no responde
// Retorna uno de: "Investigación", "Política", "Finanzas", "Escándalos", "Administración", "Otro"
func (s *CleanerService) classifyTheme(title, text string) string {
	// Si no hay cliente BART disponible, retornar "Error"
	if s.bartClient == nil {
		s.logger.Debug("Cliente BART no disponible")
		return "Error"
	}

	// Configuración de reintentos
	maxRetries := 3
	retryDelays := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second}
	timeouts := []time.Duration{120 * time.Second, 180 * time.Second, 240 * time.Second}

	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		// Crear contexto con timeout incremental
		ctx, cancel := context.WithTimeout(context.Background(), timeouts[attempt])

		theme, err := s.bartClient.ClassifyTheme(ctx, title, text)
		cancel() // Liberar recursos del contexto

		if err == nil {
			s.logger.Debug("Clasificación con BART exitosa", "theme", theme, "attempt", attempt+1)
			return theme
		}

		lastErr = err
		s.logger.Info("Error en clasificación BART, reintentando",
			"attempt", attempt+1,
			"maxRetries", maxRetries,
			"error", err.Error())

		// Si no es el último intento, esperar antes de reintentar
		if attempt < maxRetries-1 {
			s.logger.Info("Esperando antes de reintentar", "delay", retryDelays[attempt])
			time.Sleep(retryDelays[attempt])
		}
	}

	// Si todos los reintentos fallaron, loguear error y retornar "Error"
	s.logger.Error("Clasificación BART falló después de todos los reintentos", lastErr,
		"maxRetries", maxRetries)
	return "Error"
}

// classifyThemeWithRules clasifica el tema usando reglas basadas en keywords
// Retorna uno de: "Investigación", "Política", "Finanzas", "Escándalos", "Administración", "Otro"
func (s *CleanerService) classifyThemeWithRules(title, text string) string {
	fullText := strings.ToLower(title + " " + text)

	// Keywords para cada categoría
	researchKeywords := []string{
		"investigación", "investigador", "investigadores", "grupo de investigación",
		"estudio", "estudios", "hallazgo", "hallazgos", "tesis", "tesis de",
		"publicación científica", "publicación", "artículo científico",
		"proyecto de investigación", "proyecto investigativo", "investigativa",
		"investigativo", "descubrimiento", "experimento", "laboratorio",
		"ciencia", "científico", "científica", "investigación científica",
	}

	politicsKeywords := []string{
		"elección", "elecciones", "candidato", "candidatos", "candidata", "candidatas",
		"gobierno", "gobiernos", "votación", "votaciones", "partido político",
		"partidos políticos", "política", "político", "políticos", "políticas",
		"democracia", "sufragio", "urna", "voto", "votos",
	}

	financeKeywords := []string{
		"presupuesto", "presupuestos", "financiamiento", "financiamientos",
		"recursos económicos", "recursos financieros", "pago", "pagos",
		"matrícula", "matrículas", "costo", "costos", "tarifa", "tarifas",
		"inversión", "inversiones", "finanzas", "financiero", "financiera",
		"económico", "económicos", "económica", "económicas",
	}

	scandalKeywords := []string{
		"escándalo", "escándalos", "corrupción", "irregularidad", "irregularidades",
		"investigación disciplinaria", "proceso disciplinario", "sanción",
		"sanciones", "fraude", "fraudes", "malversación", "denuncia",
		"denuncias", "acusación", "acusaciones",
	}

	administrationKeywords := []string{
		"rector", "rectores", "rectora", "rectoras", "decano", "decanos",
		"decana", "decanas", "director", "directores", "directora", "directoras",
		"nombramiento administrativo", "nombramientos administrativos",
		"cargo administrativo", "cargos administrativos", "administración",
		"administrativo", "administrativos", "administrativa", "administrativas",
	}

	// Contar matches por categoría
	researchCount := 0
	politicsCount := 0
	financeCount := 0
	scandalCount := 0
	adminCount := 0

	for _, keyword := range researchKeywords {
		if strings.Contains(fullText, keyword) {
			researchCount++
		}
	}

	for _, keyword := range politicsKeywords {
		if strings.Contains(fullText, keyword) {
			politicsCount++
		}
	}

	for _, keyword := range financeKeywords {
		if strings.Contains(fullText, keyword) {
			financeCount++
		}
	}

	for _, keyword := range scandalKeywords {
		if strings.Contains(fullText, keyword) {
			scandalCount++
		}
	}

	for _, keyword := range administrationKeywords {
		if strings.Contains(fullText, keyword) {
			adminCount++
		}
	}

	// Determinar tema por mayor número de matches
	// Prioridad: Escándalos > Política > Finanzas > Administración > Investigación > Otro
	// (esto evita clasificar incorrectamente un escándalo político como "Política")
	if scandalCount > 0 {
		return "Escándalos"
	}
	if politicsCount > researchCount && politicsCount > financeCount && politicsCount > adminCount {
		return "Política"
	}
	if financeCount > researchCount && financeCount > adminCount {
		return "Finanzas"
	}
	if adminCount > researchCount {
		return "Administración"
	}
	if researchCount > 0 {
		return "Investigación"
	}

	return "Otro"
}
