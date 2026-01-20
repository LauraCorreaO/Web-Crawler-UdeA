package semantic

import (
	"context"
	"crawler/internal/domain"
	"crawler/internal/repository"
	"crawler/pkg/ai"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// SemanticService maneja la extracción de información semántica
type SemanticService struct {
	cleanedArticleRepo repository.CleanedArticleRepository
	semanticRepo       repository.SemanticArticleRepository
	aiClient           ai.Client
	logger             Logger
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// ExtractResult contiene el resultado de la extracción
type ExtractResult struct {
	TotalProcessed int
	TotalExtracted int
	Errors         []error
	Duration       time.Duration
}

// NewSemanticService crea una nueva instancia del servicio semántico
func NewSemanticService(
	cleanedArticleRepo repository.CleanedArticleRepository,
	semanticRepo repository.SemanticArticleRepository,
	aiClient ai.Client,
	logger Logger,
) *SemanticService {
	return &SemanticService{
		cleanedArticleRepo: cleanedArticleRepo,
		semanticRepo:       semanticRepo,
		aiClient:           aiClient,
		logger:             logger,
	}
}

// ExtractSemanticInfo extrae información semántica de un artículo limpiado
func (s *SemanticService) ExtractSemanticInfo(
	ctx context.Context,
	cleanedArticle *domain.CleanedArticle,
) (*domain.SemanticArticle, error) {
	if cleanedArticle == nil {
		return nil, fmt.Errorf("artículo limpiado no puede ser nil")
	}

	semantic := &domain.SemanticArticle{
		Title:          cleanedArticle.Title,
		Text:           cleanedArticle.Text,
		Date:           cleanedArticle.Date,
		DateNormalized: cleanedArticle.DateNormalized,
		URL:            cleanedArticle.URL,
		Source:         cleanedArticle.Source,
		Language:       cleanedArticle.Language,
		ContentHash:    cleanedArticle.ContentHash,
		ExtractedAt:    time.Now(),
	}

	fullText := strings.ToLower(cleanedArticle.Title + " " + cleanedArticle.Text)

	// Determinar si es artículo sobre investigación (para filtrar extracción de entidades)
	isResearchTheme := cleanedArticle.Tema == "Investigación"
	hasResearchKeywords := s.hasResearchKeywords(fullText)
	shouldUseAIForEntities := isResearchTheme || hasResearchKeywords

	// Intentar extraer entidades usando BART generativo (si está disponible y es sobre investigación)
	entitiesExtracted := false
	if s.aiClient != nil && shouldUseAIForEntities {
		entities, err := s.aiClient.ExtractEntities(cleanedArticle.Text)
		if err == nil && entities != nil {
			// Usar entidades extraídas por BART generativo (tienen contexto semántico validado)
			semantic.Researchers = entities.Researchers
			semantic.ResearchGroups = entities.ResearchGroups
			semantic.Faculties = entities.Faculties
			semantic.Centers = entities.Centers
			semantic.Organizations = entities.Organizations
			semantic.Populations = entities.Populations
			entitiesExtracted = true
			s.logger.Debug("Entidades extraídas con BART generativo", "url", cleanedArticle.URL)
		} else {
			s.logger.Debug("Error en BART generativo, usando regex como fallback", "error", err)
		}
	}

	// Fallback a regex si no se usó AI o si no es sobre investigación
	if !entitiesExtracted {
		if shouldUseAIForEntities {
			// Si es investigación pero AI falló, usar regex mejorado
			semantic.Researchers = s.extractResearchers(fullText)
			semantic.ResearchGroups = s.extractResearchGroups(fullText)
			semantic.Faculties = s.extractFaculties(fullText)
			semantic.Centers = s.extractCenters(fullText)
			semantic.Organizations = s.extractOrganizations(fullText)
			semantic.Populations = s.extractPopulations(fullText)
		} else {
			// Si NO es sobre investigación, dejar campos vacíos (evitar falsos positivos)
			semantic.Researchers = []string{}
			semantic.ResearchGroups = []string{}
			semantic.Faculties = []string{}
			semantic.Centers = []string{}
			semantic.Organizations = []string{}
			semantic.Populations = []string{}
			s.logger.Debug("No es investigación, campos de entidades vacíos", "tema", cleanedArticle.Tema)
		}
	}

	// Campos que no dependen de AI (siempre usar regex)
	semantic.ScientificAreas = s.extractScientificAreas(fullText)
	semantic.Categories = s.classifyArticle(fullText)

	// Identificar vínculo con UdeA
	semantic.UdeALink = s.identifyUdeALink(fullText, semantic)

	// Extraer información de investigación usando AI (si está disponible)
	if s.aiClient != nil {
		researchInfo, err := s.aiClient.ExtractResearchInfo(cleanedArticle.Text)
		if err != nil {
			s.logger.Error("Error extrayendo información de investigación", err, "url", cleanedArticle.URL)
			// Continuar sin información de AI
		} else {
			semantic.ResearchInfo = s.parseResearchInfo(researchInfo)
		}
	} else {
		s.logger.Debug("Cliente AI no disponible, saltando extracción de investigación")
	}

	return semantic, nil
}

// ExtractAllSemanticInfo procesa todos los artículos limpiados
func (s *SemanticService) ExtractAllSemanticInfo(ctx context.Context) (*ExtractResult, error) {
	return s.ExtractBySource(ctx, "", "")
}

// ExtractBySource procesa artículos limpiados de un periódico específico
// Si source está vacío, procesa todos los artículos
// Si theme está vacío o es "Investigación", filtra por tema="Investigación" por defecto
// Si theme es "all", procesa todos los temas sin filtrar
// Si theme tiene otro valor, usa ese tema para filtrar
func (s *SemanticService) ExtractBySource(ctx context.Context, source string, theme string) (*ExtractResult, error) {
	startTime := time.Now()
	result := &ExtractResult{
		Errors: []error{},
	}

	// Si theme está vacío, usar "Investigación" por defecto
	useThemeFilter := true
	if theme == "" {
		theme = "Investigación"
	} else if theme == "all" {
		useThemeFilter = false
	}

	// Obtener artículos limpiados filtrados por source y/o theme
	var articles []*domain.CleanedArticle
	var err error
	if useThemeFilter {
		if source != "" {
			articles, err = s.cleanedArticleRepo.FindBySourceAndTheme(ctx, source, theme, 10000)
			s.logger.Info("Iniciando extracción semántica", "source", source, "theme", theme, "total", len(articles))
		} else {
			articles, err = s.cleanedArticleRepo.FindByTheme(ctx, theme, 10000)
			s.logger.Info("Iniciando extracción semántica", "theme", theme, "total", len(articles))
		}
	} else {
		// No filtrar por tema (theme="all")
		if source != "" {
			articles, err = s.cleanedArticleRepo.FindBySource(ctx, source, 10000)
			s.logger.Info("Iniciando extracción semántica", "source", source, "total", len(articles))
		} else {
			articles, err = s.cleanedArticleRepo.GetAll(ctx, 10000, 0)
			s.logger.Info("Iniciando extracción semántica", "total", len(articles))
		}
	}

	if err != nil {
		return nil, fmt.Errorf("error obteniendo artículos limpiados: %w", err)
	}

	for _, article := range articles {
		result.TotalProcessed++

		// Verificar si ya existe
		existing, err := s.semanticRepo.FindByHash(ctx, article.ContentHash)
		if err == nil && existing != nil {
			s.logger.Debug("Artículo ya procesado", "hash", article.ContentHash)
			continue
		}

		// Extraer información semántica
		semantic, err := s.ExtractSemanticInfo(ctx, article)
		if err != nil {
			s.logger.Error("Error extrayendo información semántica", err, "url", article.URL)
			result.Errors = append(result.Errors, fmt.Errorf("error en %s: %w", article.URL, err))
			continue
		}

		// Guardar
		if err := s.semanticRepo.Save(ctx, semantic); err != nil {
			s.logger.Error("Error guardando artículo semántico", err, "url", semantic.URL)
			result.Errors = append(result.Errors, fmt.Errorf("error guardando %s: %w", semantic.URL, err))
			continue
		}

		result.TotalExtracted++

		if result.TotalExtracted%10 == 0 {
			s.logger.Info("Progreso de extracción",
				"processed", result.TotalProcessed,
				"extracted", result.TotalExtracted)
		}

		// Pequeña pausa para no sobrecargar AI
		time.Sleep(2 * time.Second)
	}

	result.Duration = time.Since(startTime)
	s.logger.Info("Extracción semántica completada",
		"processed", result.TotalProcessed,
		"extracted", result.TotalExtracted,
		"errors", len(result.Errors),
		"duration", result.Duration)

	return result, nil
}

// parseResearchInfo convierte la respuesta de AI a ResearchInfo
func (s *SemanticService) parseResearchInfo(data map[string]string) domain.ResearchInfo {
	info := domain.ResearchInfo{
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

// extractResearchers extrae nombres de investigadores
func (s *SemanticService) extractResearchers(text string) []string {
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

// extractResearchGroups extrae grupos de investigación
func (s *SemanticService) extractResearchGroups(text string) []string {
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

// extractFaculties extrae facultades
func (s *SemanticService) extractFaculties(text string) []string {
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

// extractCenters extrae centros
func (s *SemanticService) extractCenters(text string) []string {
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

// extractScientificAreas extrae áreas científicas
func (s *SemanticService) extractScientificAreas(text string) []string {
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

// extractOrganizations extrae organizaciones
func (s *SemanticService) extractOrganizations(text string) []string {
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

// extractPopulations extrae poblaciones
func (s *SemanticService) extractPopulations(text string) []string {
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

// classifyArticle clasifica el artículo en categorías
func (s *SemanticService) classifyArticle(text string) []string {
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

// identifyUdeALink identifica el vínculo con UdeA
func (s *SemanticService) identifyUdeALink(text string, semantic *domain.SemanticArticle) domain.UdeALink {
	link := domain.UdeALink{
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

// hasResearchKeywords verifica si el texto contiene keywords de investigación
func (s *SemanticService) hasResearchKeywords(text string) bool {
	keywords := []string{
		"investigación", "estudio", "publicación científica",
		"investigador", "investigadora", "hallazgo", "resultado",
		"proyecto de investigación", "artículo científico", "publicación",
		"grupo de investigación", "investigativa", "investigativo",
	}
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}
