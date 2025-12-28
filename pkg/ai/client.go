package ai

// Client define la interfaz para clientes AI
type Client interface {
	// ExtractResearchInfo extrae información de investigación de un texto
	ExtractResearchInfo(text string) (map[string]string, error)
}

