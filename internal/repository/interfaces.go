package repository

import (
	"context"
	"crawler/internal/domain"
)

// ArticleRepository define las operaciones de persistencia para artículos
type ArticleRepository interface {
	// Save guarda un artículo. Si ya existe (por hash), retorna error
	Save(ctx context.Context, article *domain.Article) error

	// SaveOrUpdate guarda o actualiza un artículo basado en el hash
	SaveOrUpdate(ctx context.Context, article *domain.Article) error

	// FindByHash busca un artículo por su hash de contenido
	FindByHash(ctx context.Context, hash string) (*domain.Article, error)

	// FindBySource busca artículos por fuente
	FindBySource(ctx context.Context, source string, limit int) ([]*domain.Article, error)

	// FindByURL busca un artículo por su URL
	FindByURL(ctx context.Context, url string) (*domain.Article, error)

	// GetAll obtiene todos los artículos (con paginación opcional)
	GetAll(ctx context.Context, limit, skip int) ([]*domain.Article, error)

	// CountBySource cuenta artículos por fuente
	CountBySource(ctx context.Context, source string) (int64, error)

	// CountAll cuenta todos los artículos
	CountAll(ctx context.Context) (int64, error)
}

// CleanedArticleRepository define las operaciones de persistencia para artículos limpiados
type CleanedArticleRepository interface {
	// Save guarda un artículo limpiado. Si ya existe (por hash), retorna error
	Save(ctx context.Context, article *domain.CleanedArticle) error

	// SaveOrUpdate guarda o actualiza un artículo limpiado basado en el hash
	SaveOrUpdate(ctx context.Context, article *domain.CleanedArticle) error

	// FindByHash busca un artículo limpiado por su hash de contenido
	FindByHash(ctx context.Context, hash string) (*domain.CleanedArticle, error)

	// ExistsByHash verifica si existe un artículo con el hash dado
	ExistsByHash(ctx context.Context, hash string) (bool, error)

	// FindBySource busca artículos limpiados por fuente
	FindBySource(ctx context.Context, source string, limit int) ([]*domain.CleanedArticle, error)

	// FindByTheme busca artículos limpiados por tema
	FindByTheme(ctx context.Context, theme string, limit int) ([]*domain.CleanedArticle, error)

	// FindBySourceAndTheme busca artículos limpiados por fuente y tema
	FindBySourceAndTheme(ctx context.Context, source, theme string, limit int) ([]*domain.CleanedArticle, error)

	// GetAll obtiene todos los artículos limpiados
	GetAll(ctx context.Context, limit, skip int) ([]*domain.CleanedArticle, error)

	// CountBySource cuenta artículos limpiados por fuente
	CountBySource(ctx context.Context, source string) (int64, error)

	// CountAll cuenta todos los artículos limpiados
	CountAll(ctx context.Context) (int64, error)

	// GetRandom obtiene un artículo aleatorio
	GetRandom(ctx context.Context) (*domain.CleanedArticle, error)
}

// SemanticArticleRepository define las operaciones de persistencia para artículos semánticos
// Nota: SentimentAnalysis e ImpactScore ahora están en colecciones separadas
type SemanticArticleRepository interface {
	// Save guarda o actualiza un artículo semántico
	Save(ctx context.Context, article *domain.SemanticArticle) error

	// FindByHash busca un artículo semántico por su hash
	FindByHash(ctx context.Context, hash string) (*domain.SemanticArticle, error)

	// FindBySource busca artículos semánticos por fuente
	FindBySource(ctx context.Context, source string, limit int) ([]*domain.SemanticArticle, error)
}

// SentimentAnalysisRepository define las operaciones para análisis de sentimiento
type SentimentAnalysisRepository interface {
	// Save guarda o actualiza un análisis de sentimiento
	Save(ctx context.Context, analysis *domain.SentimentAnalysisDocument) error

	// FindByHash busca un análisis de sentimiento por content_hash
	FindByHash(ctx context.Context, hash string) (*domain.SentimentAnalysisDocument, error)

	// FindBySource busca análisis de sentimiento por fuente (necesita join con semantic_articles)
	FindBySource(ctx context.Context, source string, limit int) ([]*domain.SentimentAnalysisDocument, error)

	// FindBySentiment busca análisis por sentimiento
	FindBySentiment(ctx context.Context, sentiment string, limit int) ([]*domain.SentimentAnalysisDocument, error)

	// CountBySentiment cuenta análisis por sentimiento
	CountBySentiment(ctx context.Context, sentiment string) (int64, error)

	// GetSentimentStats obtiene estadísticas agregadas de sentimiento
	GetSentimentStats(ctx context.Context) (map[string]interface{}, error)
}

// ImpactScoreRepository define las operaciones para impact scores
type ImpactScoreRepository interface {
	// Save guarda o actualiza un impact score
	Save(ctx context.Context, score *domain.ImpactScoreDocument) error

	// FindByHash busca un impact score por content_hash
	FindByHash(ctx context.Context, hash string) (*domain.ImpactScoreDocument, error)

	// FindBySource busca impact scores por fuente (necesita join con semantic_articles)
	FindBySource(ctx context.Context, source string, limit int) ([]*domain.ImpactScoreDocument, error)

	// FindTopByImpact obtiene impact scores ordenados por impacto
	FindTopByImpact(ctx context.Context, limit int, scoreType string) ([]*domain.ImpactScoreDocument, error)

	// GetImpactStats obtiene estadísticas agregadas de impacto
	GetImpactStats(ctx context.Context) (map[string]interface{}, error)
}
