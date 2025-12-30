package crawler

import (
	"crawler/internal/domain"
	"encoding/json"
	"fmt"
	"os"
)

// ProfileLoader maneja la carga de perfiles de sitios
type ProfileLoader struct{}

// NewProfileLoader crea una nueva instancia del cargador de perfiles
func NewProfileLoader() *ProfileLoader {
	return &ProfileLoader{}
}

// LoadProfileFromJSON carga un perfil desde un archivo JSON
func (l *ProfileLoader) LoadProfileFromJSON(filePath string) (*domain.SiteProfile, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("error leyendo archivo de perfil: %w", err)
	}

	var profile domain.SiteProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return nil, fmt.Errorf("error parseando JSON del perfil: %w", err)
	}

	if err := profile.Validate(); err != nil {
		return nil, fmt.Errorf("perfil inválido: %w", err)
	}

	return &profile, nil
}

// LoadProfileFromMap crea un perfil desde un mapa (útil para requests HTTP)
func (l *ProfileLoader) LoadProfileFromMap(data map[string]interface{}) (*domain.SiteProfile, error) {
	// Convertir mapa a JSON y luego a struct
	jsonData, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("error serializando perfil: %w", err)
	}

	var profile domain.SiteProfile
	if err := json.Unmarshal(jsonData, &profile); err != nil {
		return nil, fmt.Errorf("error parseando perfil: %w", err)
	}

	if err := profile.Validate(); err != nil {
		return nil, fmt.Errorf("perfil inválido: %w", err)
	}

	return &profile, nil
}

// LoadProfileFromBytes carga un perfil desde bytes JSON
func (l *ProfileLoader) LoadProfileFromBytes(data []byte) (*domain.SiteProfile, error) {
	var profile domain.SiteProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return nil, fmt.Errorf("error parseando JSON del perfil: %w", err)
	}

	if err := profile.Validate(); err != nil {
		return nil, fmt.Errorf("perfil inválido: %w", err)
	}

	return &profile, nil
}
