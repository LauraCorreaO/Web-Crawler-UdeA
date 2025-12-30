# Guía de Pruebas: Separación de Colecciones

Esta guía explica cómo probar que la separación de `sentiment_analysis` e `impact_score` en colecciones separadas funciona correctamente.

## Estructura de Colecciones

Después de la refactorización, tenemos tres colecciones principales:

1. **`semantic_articles`**: Contiene los artículos con información semántica
   - Campo clave: `content_hash` (identificador único del contenido)

2. **`sentiment_analyses`**: Contiene los análisis de sentimiento
   - Campo clave: `content_hash` (FK a `semantic_articles`)
   - Campos inline: Todos los campos de `SentimentAnalysis`

3. **`impact_scores`**: Contiene los scores de impacto
   - Campo clave: `content_hash` (FK a `semantic_articles`)
   - Campos inline: Todos los campos de `ImpactScore`

## Pruebas Básicas

### 1. Verificar que el servidor está corriendo

```bash
curl http://localhost:8080/health
```

O usando PowerShell:
```powershell
Invoke-RestMethod -Uri "http://localhost:8080/health" -Method GET
```

### 2. Obtener estadísticas de sentimiento

```bash
curl http://localhost:8080/sentiment/stats
```

Esto debe devolver estadísticas desde la colección `sentiment_analyses`.

### 3. Obtener estadísticas de impacto

```bash
curl http://localhost:8080/impact/stats
```

Esto debe devolver estadísticas desde la colección `impact_scores`.

### 4. Obtener artículos por sentimiento

```bash
curl "http://localhost:8080/sentiment/articles?sentiment=positive&limit=5"
```

Esto debe devolver documentos de la colección `sentiment_analyses`.

### 5. Obtener top artículos por impacto

```bash
curl "http://localhost:8080/impact/top?limit=5"
```

Esto debe devolver documentos de la colección `impact_scores`.

## Pruebas de Flujo Completo

### Paso 1: Crawler (si no tienes artículos)

```bash
curl -X POST http://localhost:8080/crawl/generic \
  -H "Content-Type: application/json" \
  -d '{
    "keyword": "Universidad de Antioquia",
    "max_articles": 10,
    "profile": {
      "name": "El Tiempo",
      "allowed_domains": ["www.eltiempo.com"],
      "base_url": "https://www.eltiempo.com",
      "search_url_template": "https://www.eltiempo.com/buscar?q={keyword}",
      "article_link_selectors": ["h3.c-article__title a"],
      "title_selectors": ["h1.c-article_title"],
      "date_selectors": ["time"],
      "body_selectors": ["section.u-estructura__cuerpo"],
      "skip_patterns": ["facebook", "twitter"],
      "requires_js": false
    }
  }'
```

### Paso 2: Limpieza

```bash
curl -X POST "http://localhost:8080/clean/articles?source=El Tiempo"
```

### Paso 3: Extracción Semántica

```bash
curl -X POST "http://localhost:8080/extract/semantic?source=El Tiempo"
```

### Paso 4: Análisis de Sentimiento

```bash
curl -X POST "http://localhost:8080/sentiment/analyze?source=El Tiempo"
```

**Verificación**: Después de este paso, verifica en MongoDB:

```javascript
// Conectar a MongoDB
use crawler_db

// Verificar que se crearon documentos en sentiment_analyses
db.sentiment_analyses.find().limit(1).pretty()

// Verificar que tienen content_hash
db.sentiment_analyses.find({}, {content_hash: 1, overall_sentiment: 1}).limit(5)
```

### Paso 5: Cálculo de Impact Score

```bash
curl -X POST "http://localhost:8080/impact/calculate?source=El Tiempo"
```

**Verificación**: Después de este paso, verifica en MongoDB:

```javascript
// Verificar que se crearon documentos en impact_scores
db.impact_scores.find().limit(1).pretty()

// Verificar que tienen content_hash
db.impact_scores.find({}, {content_hash: 1, total_score: 1}).limit(5)
```

## Verificación de Integridad de Datos

### Verificar que los content_hash coinciden

En MongoDB, ejecuta:

```javascript
// Obtener un content_hash de semantic_articles
var semanticArticle = db.semantic_articles.findOne({}, {content_hash: 1, title: 1})
var hash = semanticArticle.content_hash

// Verificar que existe en sentiment_analyses
var sentiment = db.sentiment_analyses.findOne({content_hash: hash})
print("Sentiment Analysis encontrado: " + (sentiment ? "Sí" : "No"))

// Verificar que existe en impact_scores
var impact = db.impact_scores.findOne({content_hash: hash})
print("Impact Score encontrado: " + (impact ? "Sí" : "No"))

// Mostrar todos los datos relacionados
print("\n=== Datos Relacionados ===")
print("Semantic Article:")
printjson(semanticArticle)
print("\nSentiment Analysis:")
printjson(sentiment)
print("\nImpact Score:")
printjson(impact)
```

### Verificar que no hay datos huérfanos

```javascript
// Encontrar sentiment_analyses sin semantic_article correspondiente
db.sentiment_analyses.find().forEach(function(sentiment) {
    var semantic = db.semantic_articles.findOne({content_hash: sentiment.content_hash})
    if (!semantic) {
        print("Sentiment Analysis huérfano encontrado: " + sentiment.content_hash)
    }
})

// Encontrar impact_scores sin semantic_article correspondiente
db.impact_scores.find().forEach(function(impact) {
    var semantic = db.semantic_articles.findOne({content_hash: impact.content_hash})
    if (!semantic) {
        print("Impact Score huérfano encontrado: " + impact.content_hash)
    }
})
```

## Pruebas con Scripts Automatizados

### PowerShell (Windows)

```powershell
.\test_separated_collections_powershell.ps1
```

### HTTP File (VS Code REST Client)

Abre `test_separated_collections.http` en VS Code y ejecuta cada request.

## Verificación de Rendimiento

### Contar documentos en cada colección

```javascript
print("Semantic Articles: " + db.semantic_articles.countDocuments())
print("Sentiment Analyses: " + db.sentiment_analyses.countDocuments())
print("Impact Scores: " + db.impact_scores.countDocuments())
```

### Verificar índices

```javascript
// Verificar índices en sentiment_analyses
db.sentiment_analyses.getIndexes()

// Verificar índices en impact_scores
db.impact_scores.getIndexes()

// Asegurarse de que hay índice en content_hash
db.sentiment_analyses.createIndex({content_hash: 1})
db.impact_scores.createIndex({content_hash: 1})
```

## Problemas Comunes

### 1. Error: "No se encontró SentimentAnalysis para content_hash"

**Causa**: El análisis de sentimiento no se ha ejecutado aún.

**Solución**: Ejecuta `POST /sentiment/analyze?source=<nombre_periodico>` primero.

### 2. Error: "No se encontró ImpactScore para content_hash"

**Causa**: El cálculo de impacto no se ha ejecutado aún.

**Solución**: Ejecuta `POST /impact/calculate?source=<nombre_periodico>` primero.

### 3. Los content_hash no coinciden

**Causa**: Puede haber un problema en cómo se calcula el `content_hash` en diferentes etapas.

**Solución**: Verifica que el `content_hash` se calcula de la misma manera en todas las etapas (usando el mismo texto del artículo).

## Notas Importantes

1. **Orden de ejecución**: Asegúrate de ejecutar los procesos en este orden:
   - Crawler → Clean → Semantic → Sentiment → Impact

2. **Content Hash**: El `content_hash` debe ser el mismo en todas las colecciones para el mismo artículo. Se calcula a partir del texto del artículo.

3. **Separación**: Los documentos de `sentiment_analyses` e `impact_scores` son independientes. Puedes tener uno sin el otro, pero ambos deben referenciar un `semantic_article` existente.

