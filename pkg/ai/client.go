package ai

// ExtractedEntities representa las entidades extraídas de un texto
type ExtractedEntities struct {
	Researchers    []string `json:"researchers"`
	ResearchGroups []string `json:"research_groups"`
	Faculties      []string `json:"faculties"`
	Centers        []string `json:"centers"`
	Organizations  []string `json:"organizations"`
	Populations    []string `json:"populations"`
}

// Client define la interfaz para clientes AI
type Client interface {
	// ExtractResearchInfo extrae información de investigación de un texto
	ExtractResearchInfo(text string) (map[string]string, error)

	// ExtractEntities extrae entidades (investigadores, facultades, grupos, etc.) con contexto semántico
	// Retorna nil, error si no está disponible o falla
	ExtractEntities(text string) (*ExtractedEntities, error)
}
