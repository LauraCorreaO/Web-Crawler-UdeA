package ai

// Client define la interfaz para clientes AI
type Client interface {
	// GenerateContent genera contenido basado en un prompt
	GenerateContent(prompt string) (string, error)
}
