package domain

// SiteProfile define la configuración para hacer scraping de un sitio web
type SiteProfile struct {
	// Información básica
	Name              string   `json:"name"`                // Nombre del sitio
	AllowedDomains    []string `json:"allowed_domains"`     // Dominios permitidos
	BaseURL           string   `json:"base_url"`            // URL base para URLs relativas
	SearchURLTemplate string   `json:"search_url_template"` // Template: "https://site.com/search?q={keyword}"

	// Selectores para encontrar enlaces de artículos
	ArticleLinkSelectors []string `json:"article_link_selectors"` // ["h3 a", ".article-link"]

	// Selectores para extraer contenido del artículo
	TitleSelectors []string `json:"title_selectors"` // ["h1", ".title"]
	DateSelectors  []string `json:"date_selectors"`  // ["time", ".date"]
	BodySelectors  []string `json:"body_selectors"`  // ["article p", ".content p"]

	// Filtros
	SkipPatterns        []string `json:"skip_patterns"`         // ["facebook", "twitter"]
	ValidSections       []string `json:"valid_sections"`        // ["/news/", "/articles/"]
	RequireKeywordMatch bool     `json:"require_keyword_match"` // Validar que keyword esté en contenido

	// Configuración avanzada
	MaxArticles        int    `json:"max_articles"`        // Límite de artículos a extraer
	ArticleContainer   string `json:"article_container"`   // Selector del contenedor de artículo (opcional)
	MaxPages           int    `json:"max_pages"`           // Límite de páginas a recorrer
	PaginationSelector string `json:"pagination_selector"` // Selector para siguiente página (opcional)
	RequiresJS         bool   `json:"requires_js"`         // Indica si el sitio requiere JavaScript para cargar contenido
	JSWaitTime         int    `json:"js_wait_time"`        // Tiempo de espera en segundos para que JS cargue (default: 3)
}

// Validate valida que el perfil tenga los campos mínimos requeridos
func (p *SiteProfile) Validate() error {
	if p.Name == "" {
		return &ValidationError{Field: "name", Message: "el nombre del sitio es requerido"}
	}
	if len(p.AllowedDomains) == 0 {
		return &ValidationError{Field: "allowed_domains", Message: "al menos un dominio permitido es requerido"}
	}
	if p.SearchURLTemplate == "" {
		return &ValidationError{Field: "search_url_template", Message: "el template de URL de búsqueda es requerido"}
	}
	if len(p.ArticleLinkSelectors) == 0 {
		return &ValidationError{Field: "article_link_selectors", Message: "al menos un selector de enlaces es requerido"}
	}
	if len(p.TitleSelectors) == 0 {
		return &ValidationError{Field: "title_selectors", Message: "al menos un selector de título es requerido"}
	}
	if len(p.BodySelectors) == 0 {
		return &ValidationError{Field: "body_selectors", Message: "al menos un selector de cuerpo es requerido"}
	}
	if p.BaseURL == "" {
		return &ValidationError{Field: "base_url", Message: "la URL base es requerida"}
	}
	return nil
}

// ValidationError representa un error de validación
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}
