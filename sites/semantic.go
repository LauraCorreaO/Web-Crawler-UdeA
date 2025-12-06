package sites

import (
	"context"
	"crawler/ai"
	"crawler/db"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

type SemanticArticle struct {
	Title          string    `bson:"title"`
	Text           string    `bson:"text"`
	Date           string    `bson:"date"`
	DateNormalized time.Time `bson:"date_normalized"`
	URL            string    `bson:"url"`
	Source         string    `bson:"source"`
	Language       string    `bson:"language"`
	ContentHash    string    `bson:"content_hash"`

	Researchers     []string `bson:"researchers"`
	ResearchGroups  []string `bson:"research_groups"`
	Faculties       []string `bson:"faculties"`
	Centers         []string `bson:"centers"`
	ScientificAreas []string `bson:"scientific_areas"`
	Organizations   []string `bson:"organizations"`
	Populations     []string `bson:"populations"`

	Categories []string `bson:"categories"`

	UdeALink UdeALink `bson:"udea_link"`

	ResearchInfo ResearchInfo `bson:"research_info"`

	ExtractedAt time.Time `bson:"extracted_at"`

	SentimentAnalysis SentimentAnalysis `bson:"sentiment_analysis"`

	ImpactScore ImpactScore `bson:"impact_score"`
}

type UdeALink struct {
	HasDirectMention     bool     `bson:"has_direct_mention"`
	HasResearcherMention bool     `bson:"has_researcher_mention"`
	HasGroupMention      bool     `bson:"has_group_mention"`
	HasInstitutionalRole bool     `bson:"has_institutional_role"`
	HasScientificOutput  bool     `bson:"has_scientific_output"`
	LinkStrength         float64  `bson:"link_strength"`
	LinkReasons          []string `bson:"link_reasons"`
}

type ResearchInfo struct {
	StudyDescription string   `bson:"study_description"`
	Findings         []string `bson:"findings"`
	Project          string   `bson:"project"`
	Results          []string `bson:"results"`
	SocialImpact     string   `bson:"social_impact"`
	ResearchSummary  string   `bson:"research_summary"`
}

type SentimentAnalysis struct {
	// Sentimiento general
	OverallSentiment string  `bson:"overall_sentiment"` // "positive", "negative", "neutral"
	SentimentScore   float64 `bson:"sentiment_score"`   // -1.0 (muy negativo) a 1.0 (muy positivo)
	Confidence       float64 `bson:"confidence"`        // 0.0 a 1.0

	// Sentimientos específicos por tema
	HealthImpact   ImpactSentiment `bson:"health_impact"`   // Impacto en salud
	SocialImpact   ImpactSentiment `bson:"social_impact"`   // Impacto social
	EconomicImpact ImpactSentiment `bson:"economic_impact"` // Impacto económico

	// Análisis detallado
	PositiveAspects []string `bson:"positive_aspects"` // Aspectos positivos mencionados
	NegativeAspects []string `bson:"negative_aspects"` // Aspectos negativos mencionados
	NeutralAspects  []string `bson:"neutral_aspects"`  // Aspectos neutrales

	// Emociones detectadas
	Emotions []string `bson:"emotions"` // esperanza, preocupación, urgencia, optimismo, etc.

	// Palabras clave de sentimiento
	PositiveKeywords []string `bson:"positive_keywords"`
	NegativeKeywords []string `bson:"negative_keywords"`

	// Contexto
	IsCrisis        bool   `bson:"is_crisis"`        // ¿Es sobre una crisis?
	IsBreakthrough  bool   `bson:"is_breakthrough"`  // ¿Es un avance/logro?
	RequiresAction  bool   `bson:"requires_action"`  // ¿Requiere acción urgente?
	ToneDescription string `bson:"tone_description"` // Descripción del tono general
	// Metadata
	Source     string    `bson:"source"`      // "rules" or "gemini"
	ComputedAt time.Time `bson:"computed_at"` // cuándo se calculó
}

type ImpactSentiment struct {
	Sentiment   string   `bson:"sentiment"`   // "positive", "negative", "neutral", "mixed"
	Score       float64  `bson:"score"`       // -1.0 a 1.0
	Indicators  []string `bson:"indicators"`  // Frases que indican el sentimiento
	Description string   `bson:"description"` // Descripción del impacto
}

type ImpactScore struct {
	// Score total (0-100)
	TotalScore float64 `bson:"total_score"`

	// Componentes del score
	UdeARelevance     ComponentScore `bson:"udea_relevance"`     // 30%
	ThematicImpact    ComponentScore `bson:"thematic_impact"`    // 20%
	SentimentScore    ComponentScore `bson:"sentiment_score"`    // 20%
	MediaReach        ComponentScore `bson:"media_reach"`        // 20%
	ContributionDepth ComponentScore `bson:"contribution_depth"` // 10%

	// Métricas alternativas (para el IIS)
	MediaExposure     float64 `bson:"media_exposure"`     // EM (0-100)
	SentimentPolarity float64 `bson:"sentiment_polarity"` // SP (0-100)
	PolicyInfluence   float64 `bson:"policy_influence"`   // PP (0-100)
	EngagementScore   float64 `bson:"engagement_score"`   // ES (0-100)

	// IIS (Integrated Impact Score)
	IIS float64 `bson:"iis"` // 0.35(EM) + 0.25(SP) + 0.25(PP) + 0.15(ES)

	// Metadata
	CalculatedAt time.Time `bson:"calculated_at"`
	Version      string    `bson:"version"` // "v1.0"
}

// ComponentScore componente individual del score
type ComponentScore struct {
	Score       float64  `bson:"score"`       // 0-100
	Weight      float64  `bson:"weight"`      // Peso en el cálculo total
	Explanation string   `bson:"explanation"` // Explicación del puntaje
	Factors     []string `bson:"factors"`     // Factores que contribuyen
}

func ExtractSemanticInfo(article CleanedArticle) (SemanticArticle, error) {
	semantic := SemanticArticle{
		Title:          article.Title,
		Text:           article.Text,
		Date:           article.Date,
		DateNormalized: article.DateNormalized,
		URL:            article.URL,
		Source:         article.Source,
		Language:       article.Language,
		ContentHash:    article.ContentHash,
		ExtractedAt:    time.Now(),
	}

	fullText := strings.ToLower(article.Title + " " + article.Text)

	semantic.Researchers = extractResearchers(fullText)
	semantic.ResearchGroups = extractResearchGroups(fullText)
	semantic.Faculties = extractFaculties(fullText)
	semantic.Centers = extractCenters(fullText)
	semantic.ScientificAreas = extractScientificAreas(fullText)
	semantic.Organizations = extractOrganizations(fullText)
	semantic.Populations = extractPopulations(fullText)

	semantic.Categories = classifyArticle(fullText)

	semantic.UdeALink = identifyUdeALink(fullText, semantic)

	researchInfo, err := ai.ExtractResearchInfo(article.Text)
	if err != nil {
		fmt.Printf("Error extrayendo información de investigación: %v\n", err)
	} else {
		semantic.ResearchInfo = parseResearchInfo(researchInfo)
	}

	// Antes de recalcular, intentar reutilizar un análisis ya existente en la DB
	fmt.Println("Analizando sentimiento... (revisando DB para reuse)")
	collection := db.GetCollection("semantic_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var existing SemanticArticle
	err = collection.FindOne(ctx, bson.M{"content_hash": semantic.ContentHash}).Decode(&existing)
	if err == nil && existing.SentimentAnalysis.Source == "gemini" {
		// Reusar análisis hecho previamente con Gemini
		semantic.SentimentAnalysis = existing.SentimentAnalysis
		fmt.Printf("Reutilizado sentimiento desde DB (gemini): %s (score: %.2f)\n",
			semantic.SentimentAnalysis.OverallSentiment,
			semantic.SentimentAnalysis.SentimentScore)
	} else {
		sentimentAnalysis, err := AnalyzeSentiment(article)
		if err != nil {
			fmt.Printf("Error en análisis de sentimiento: %v\n", err)
		} else {
			semantic.SentimentAnalysis = sentimentAnalysis
			fmt.Printf("Sentimiento: %s (score: %.2f)\n",
				sentimentAnalysis.OverallSentiment,
				sentimentAnalysis.SentimentScore)
		}
	}

	return semantic, nil
}

func parseResearchInfo(data map[string]string) ResearchInfo {
	info := ResearchInfo{
		StudyDescription: data["study_description"],
		Project:          data["project"],
		SocialImpact:     data["social_impact"],
		ResearchSummary:  data["research_summary"],
	}

	if findingsStr := data["findings"]; findingsStr != "" {
		info.Findings = strings.Split(findingsStr, "|")
		for i := range info.Findings {
			info.Findings[i] = strings.TrimSpace(info.Findings[i])
		}
	}

	if resultsStr := data["results"]; resultsStr != "" {
		info.Results = strings.Split(resultsStr, "|")
		for i := range info.Results {
			info.Results[i] = strings.TrimSpace(info.Results[i])
		}
	}

	return info
}

func extractResearchers(text string) []string {
	var researchers []string
	seen := make(map[string]bool)

	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?:dr\.?|doctor|prof\.?|profesor|profesora|investigador|investigadora)\s+([A-ZÁÉÍÓÚÑ][a-záéíóúñ]+\s+[A-ZÁÉÍÓÚÑ][a-záéíóúñ]+(?:\s+[A-ZÁÉÍÓÚÑ][a-záéíóúñ]+)?)`),
		regexp.MustCompile(`([A-ZÁÉÍÓÚÑ][a-záéíóúñ]+\s+[A-ZÁÉÍÓÚÑ][a-záéíóúñ]+)\s+(?:de la universidad|de udea|investigador)`),
	}

	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatch(text, -1)
		for _, match := range matches {
			if len(match) > 1 {
				name := strings.TrimSpace(match[1])
				if !seen[name] && len(name) > 5 {
					seen[name] = true
					researchers = append(researchers, name)
				}
			}
		}
	}

	return researchers
}

func extractResearchGroups(text string) []string {
	var groups []string
	seen := make(map[string]bool)

	patterns := []*regexp.Regexp{
		regexp.MustCompile(`grupo\s+de\s+investigaci[oó]n\s+([A-ZÁÉÍÓÚÑ][^,\.]+)`),
		regexp.MustCompile(`grupo\s+([A-ZÁÉÍÓÚÑ][^,\.]+?)(?:\s+de\s+la\s+universidad|udea)`),
	}

	knownGroups := []string{
		"GIDEP", "CIMAD", "GIDPAD", "GIIP", "GRUPO DE INGENIERÍA",
	}

	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatch(text, -1)
		for _, match := range matches {
			if len(match) > 1 {
				group := strings.TrimSpace(match[1])
				if !seen[group] && len(group) > 3 {
					seen[group] = true
					groups = append(groups, group)
				}
			}
		}
	}

	for _, group := range knownGroups {
		if strings.Contains(text, strings.ToLower(group)) && !seen[group] {
			seen[group] = true
			groups = append(groups, group)
		}
	}

	return groups
}

func extractFaculties(text string) []string {
	var faculties []string
	seen := make(map[string]bool)

	facultyList := []string{
		"facultad de medicina",
		"facultad de ingeniería",
		"facultad de ciencias exactas",
		"facultad de ciencias humanas",
		"facultad de ciencias económicas",
		"facultad de derecho",
		"facultad de artes",
		"facultad de enfermería",
		"facultad de odontología",
		"facultad de farmacia",
		"facultad de educación",
		"facultad de comunicaciones",
		"facultad de arquitectura",
	}

	for _, faculty := range facultyList {
		if strings.Contains(text, faculty) && !seen[faculty] {
			seen[faculty] = true
			faculties = append(faculties, faculty)
		}
	}

	return faculties
}

func extractCenters(text string) []string {
	var centers []string
	seen := make(map[string]bool)

	centerList := []string{
		"siu", "sistema de información universitaria",
		"cib", "centro de investigación biomédica",
		"cenm", "centro de estudios",
		"centro de investigación",
		"centro de desarrollo",
	}

	for _, center := range centerList {
		if strings.Contains(text, center) && !seen[center] {
			seen[center] = true
			centers = append(centers, center)
		}
	}

	return centers
}

func extractScientificAreas(text string) []string {
	var areas []string
	seen := make(map[string]bool)

	areaKeywords := map[string]string{
		"salud":            "Salud",
		"medicina":         "Salud",
		"salud pública":    "Salud",
		"enfermedad":       "Salud",
		"tratamiento":      "Salud",
		"tecnología":       "Ciencia y Tecnología",
		"ciencia":          "Ciencia y Tecnología",
		"innovación":       "Ciencia y Tecnología",
		"desarrollo":       "Ciencia y Tecnología",
		"educación":        "Educación",
		"enseñanza":        "Educación",
		"pedagogía":        "Educación",
		"medio ambiente":   "Medio ambiente",
		"ambiental":        "Medio ambiente",
		"sostenibilidad":   "Medio ambiente",
		"cambio climático": "Medio ambiente",
	}

	textLower := strings.ToLower(text)
	for keyword, area := range areaKeywords {
		if strings.Contains(textLower, keyword) && !seen[area] {
			seen[area] = true
			areas = append(areas, area)
		}
	}

	return areas
}

func extractOrganizations(text string) []string {
	var organizations []string
	seen := make(map[string]bool)

	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?:ministerio|ministerio de)\s+([A-ZÁÉÍÓÚÑ][^,\.]+)`),
		regexp.MustCompile(`(?:organización|organización de)\s+([A-ZÁÉÍÓÚÑ][^,\.]+)`),
		regexp.MustCompile(`(?:instituto|instituto de)\s+([A-ZÁÉÍÓÚÑ][^,\.]+)`),
		regexp.MustCompile(`(?:universidad|universidad de)\s+([A-ZÁÉÍÓÚÑ][^,\.]+?)(?:\s+(?:de|del|la))?`),
	}

	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatch(text, -1)
		for _, match := range matches {
			if len(match) > 1 {
				org := strings.TrimSpace(match[1])
				if !strings.Contains(org, "antioquia") && !seen[org] && len(org) > 3 {
					seen[org] = true
					organizations = append(organizations, org)
				}
			}
		}
	}

	return organizations
}

func extractPopulations(text string) []string {
	var populations []string
	seen := make(map[string]bool)

	patterns := []*regexp.Regexp{
		regexp.MustCompile(`comunidad\s+de\s+([^,\.]+)`),
		regexp.MustCompile(`población\s+de\s+([^,\.]+)`),
		regexp.MustCompile(`(?:niños|niñas|jóvenes|adultos|ancianos|mujeres|hombres)\s+(?:de|en)\s+([^,\.]+)`),
	}

	commonPopulations := []string{
		"comunidad académica",
		"estudiantes",
		"población vulnerable",
		"comunidad educativa",
		"sociedad",
	}

	for _, pop := range commonPopulations {
		if strings.Contains(text, pop) && !seen[pop] {
			seen[pop] = true
			populations = append(populations, pop)
		}
	}

	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatch(text, -1)
		for _, match := range matches {
			if len(match) > 1 {
				pop := strings.TrimSpace(match[1])
				if !seen[pop] && len(pop) > 3 {
					seen[pop] = true
					populations = append(populations, pop)
				}
			}
		}
	}

	return populations
}

func classifyArticle(text string) []string {
	var categories []string
	seen := make(map[string]bool)

	categoryKeywords := map[string][]string{
		"Ciencia y Tecnología": {
			"tecnología", "innovación", "ciencia", "investigación científica",
			"desarrollo tecnológico", "avance científico", "descubrimiento",
		},
		"Salud": {
			"salud", "medicina", "enfermedad", "tratamiento", "paciente",
			"salud pública", "medicina", "hospital", "clínica",
		},
		"Medio ambiente": {
			"medio ambiente", "ambiental", "sostenibilidad", "cambio climático",
			"ecología", "biodiversidad", "conservación",
		},
		"Educación": {
			"educación", "enseñanza", "pedagogía", "estudiante", "docente",
			"académico", "universidad", "formación",
		},
		"Sociedad": {
			"sociedad", "comunidad", "social", "población", "ciudadano",
			"gente", "público",
		},
		"Política pública": {
			"política pública", "gobierno", "política", "político",
			"ministro", "ley", "decreto", "regulación",
		},
		"Innovación": {
			"innovación", "emprendimiento", "startup", "negocio",
			"empresa", "desarrollo económico",
		},
		"Cultura científica": {
			"cultura científica", "divulgación", "investigación",
			"conocimiento científico", "ciencia ciudadana",
		},
	}

	textLower := strings.ToLower(text)

	for category, keywords := range categoryKeywords {
		for _, keyword := range keywords {
			if strings.Contains(textLower, keyword) && !seen[category] {
				seen[category] = true
				categories = append(categories, category)
				break
			}
		}
	}

	return categories
}

func identifyUdeALink(text string, semantic SemanticArticle) UdeALink {
	link := UdeALink{
		LinkReasons: []string{},
	}

	udeaMentions := []string{
		"universidad de antioquia",
		"universidad de antioquia udea",
		"udea",
		"universidad de antioquia (udea)",
	}

	textLower := strings.ToLower(text)
	for _, mention := range udeaMentions {
		if strings.Contains(textLower, mention) {
			link.HasDirectMention = true
			link.LinkReasons = append(link.LinkReasons, "Mención directa a UdeA")
			break
		}
	}

	if len(semantic.Researchers) > 0 {
		link.HasResearcherMention = true
		link.LinkReasons = append(link.LinkReasons, fmt.Sprintf("Menciona investigadores: %v", semantic.Researchers))
	}

	if len(semantic.ResearchGroups) > 0 {
		link.HasGroupMention = true
		link.LinkReasons = append(link.LinkReasons, fmt.Sprintf("Menciona grupos de investigación: %v", semantic.ResearchGroups))
	}

	institutionalKeywords := []string{
		"participación", "colaboración", "alianza", "convenio",
		"acuerdo", "proyecto conjunto",
	}
	for _, keyword := range institutionalKeywords {
		if strings.Contains(textLower, keyword) {
			link.HasInstitutionalRole = true
			link.LinkReasons = append(link.LinkReasons, "Participación institucional mencionada")
			break
		}
	}

	scientificKeywords := []string{
		"estudio", "investigación", "publicación", "artículo científico",
		"hallazgo", "resultado", "proyecto de investigación",
	}
	for _, keyword := range scientificKeywords {
		if strings.Contains(textLower, keyword) {
			link.HasScientificOutput = true
			link.LinkReasons = append(link.LinkReasons, "Producción científica mencionada")
			break
		}
	}

	score := 0.0
	if link.HasDirectMention {
		score += 0.4
	}
	if link.HasResearcherMention {
		score += 0.2
	}
	if link.HasGroupMention {
		score += 0.2
	}
	if link.HasInstitutionalRole {
		score += 0.1
	}
	if link.HasScientificOutput {
		score += 0.1
	}

	link.LinkStrength = score
	if link.LinkStrength > 1.0 {
		link.LinkStrength = 1.0
	}

	return link
}

func SaveSemanticArticle(article SemanticArticle) error {
	collection := db.GetCollection("semantic_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var existing SemanticArticle
	err := collection.FindOne(ctx, bson.M{"content_hash": article.ContentHash}).Decode(&existing)
	if err == nil {
		_, err = collection.ReplaceOne(ctx, bson.M{"content_hash": article.ContentHash}, article)
		if err != nil {
			return fmt.Errorf("error actualizando artículo semántico: %w", err)
		}
		return nil
	}

	_, err = collection.InsertOne(ctx, article)
	if err != nil {
		return fmt.Errorf("error guardando artículo semántico: %w", err)
	}

	return nil
}

func ExtractAllSemanticInfo() (int, int, error) {
	collection := db.GetCollection("raw_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
	defer cancel()

	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return 0, 0, fmt.Errorf("error obteniendo artículos: %w", err)
	}
	defer cursor.Close(ctx)

	processed := 0
	errors := 0

	for cursor.Next(ctx) {
		var article CleanedArticle
		if err := cursor.Decode(&article); err != nil {
			fmt.Printf("Error decodificando artículo: %v\n", err)
			errors++
			continue
		}

		semantic, err := ExtractSemanticInfo(article)
		if err != nil {
			fmt.Printf("Error extrayendo información semántica: %v\n", err)
			errors++
			continue
		}

		err = SaveSemanticArticle(semantic)
		if err != nil {
			fmt.Printf("Error guardando artículo semántico: %v\n", err)
			errors++
			continue
		}

		processed++
		if processed%10 == 0 {
			fmt.Printf("Procesados %d artículos...\n", processed)
		}

		time.Sleep(2000 * time.Millisecond)
	}

	if err := cursor.Err(); err != nil {
		return processed, errors, fmt.Errorf("error iterando artículos: %w", err)
	}

	return processed, errors, nil
}

func GetArticleByHash(contentHash string) (CleanedArticle, error) {
	collection := db.GetCollection("raw_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var article CleanedArticle
	err := collection.FindOne(ctx, bson.M{"content_hash": contentHash}).Decode(&article)
	if err != nil {
		return CleanedArticle{}, fmt.Errorf("artículo no encontrado: %w", err)
	}

	return article, nil
}

func GetRandomArticle() (CleanedArticle, error) {
	collection := db.GetCollection("raw_articles")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pipeline := []bson.M{
		{"$sample": bson.M{"size": 1}},
	}

	cursor, err := collection.Aggregate(ctx, pipeline)
	if err != nil {
		return CleanedArticle{}, fmt.Errorf("error obteniendo artículo aleatorio: %w", err)
	}
	defer cursor.Close(ctx)

	var articles []CleanedArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return CleanedArticle{}, fmt.Errorf("error decodificando artículo: %w", err)
	}

	if len(articles) == 0 {
		return CleanedArticle{}, fmt.Errorf("no hay artículos en raw_articles")
	}

	return articles[0], nil
}
