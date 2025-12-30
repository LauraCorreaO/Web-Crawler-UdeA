# Script de Pruebas para Verificar Separación de Colecciones
# Este script verifica que sentiment_analysis e impact_score están en colecciones separadas

$baseUrl = "http://localhost:8080"

Write-Host "=== Pruebas de Separación de Colecciones ===" -ForegroundColor Cyan
Write-Host ""

# 1. Verificar que el servidor está corriendo
Write-Host "1. Verificando salud del servidor..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$baseUrl/health" -Method GET
    Write-Host "✓ Servidor está corriendo" -ForegroundColor Green
    Write-Host "  Respuesta: $($response | ConvertTo-Json)" -ForegroundColor Gray
} catch {
    Write-Host "✗ Error: El servidor no está corriendo o no responde" -ForegroundColor Red
    Write-Host "  Error: $_" -ForegroundColor Red
    exit 1
}
Write-Host ""

# 2. Obtener estadísticas de sentimiento
Write-Host "2. Obteniendo estadísticas de sentimiento..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$baseUrl/sentiment/stats" -Method GET
    Write-Host "✓ Estadísticas de sentimiento obtenidas" -ForegroundColor Green
    Write-Host "  Respuesta: $($response | ConvertTo-Json -Depth 5)" -ForegroundColor Gray
} catch {
    Write-Host "✗ Error obteniendo estadísticas de sentimiento" -ForegroundColor Red
    Write-Host "  Error: $_" -ForegroundColor Red
}
Write-Host ""

# 3. Obtener estadísticas de impacto
Write-Host "3. Obteniendo estadísticas de impacto..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$baseUrl/impact/stats" -Method GET
    Write-Host "✓ Estadísticas de impacto obtenidas" -ForegroundColor Green
    Write-Host "  Respuesta: $($response | ConvertTo-Json -Depth 5)" -ForegroundColor Gray
} catch {
    Write-Host "✗ Error obteniendo estadísticas de impacto" -ForegroundColor Red
    Write-Host "  Error: $_" -ForegroundColor Red
}
Write-Host ""

# 4. Obtener artículos por sentimiento
Write-Host "4. Obteniendo artículos con sentimiento positivo..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$baseUrl/sentiment/articles?sentiment=positive&limit=5" -Method GET
    Write-Host "✓ Artículos obtenidos: $($response.count)" -ForegroundColor Green
    if ($response.count -gt 0) {
        Write-Host "  Primer artículo:" -ForegroundColor Gray
        Write-Host "    Content Hash: $($response.data[0].content_hash)" -ForegroundColor Gray
        Write-Host "    Sentiment: $($response.data[0].overall_sentiment)" -ForegroundColor Gray
    }
} catch {
    Write-Host "✗ Error obteniendo artículos por sentimiento" -ForegroundColor Red
    Write-Host "  Error: $_" -ForegroundColor Red
}
Write-Host ""

# 5. Obtener top artículos por impacto
Write-Host "5. Obteniendo top artículos por impacto..." -ForegroundColor Yellow
try {
    $response = Invoke-RestMethod -Uri "$baseUrl/impact/top?limit=5" -Method GET
    Write-Host "✓ Top artículos obtenidos: $($response.count)" -ForegroundColor Green
    if ($response.count -gt 0) {
        Write-Host "  Primer artículo:" -ForegroundColor Gray
        Write-Host "    Content Hash: $($response.data[0].content_hash)" -ForegroundColor Gray
        Write-Host "    Total Score: $($response.data[0].total_score)" -ForegroundColor Gray
    }
} catch {
    Write-Host "✗ Error obteniendo top artículos por impacto" -ForegroundColor Red
    Write-Host "  Error: $_" -ForegroundColor Red
}
Write-Host ""

# 6. Verificar que los content_hash coinciden entre colecciones
Write-Host "6. Verificando vinculación por content_hash..." -ForegroundColor Yellow
Write-Host "  (Nota: Esto requiere verificar manualmente en MongoDB)" -ForegroundColor Gray
Write-Host "  - Colección: sentiment_analyses -> campo: content_hash" -ForegroundColor Gray
Write-Host "  - Colección: impact_scores -> campo: content_hash" -ForegroundColor Gray
Write-Host "  - Colección: semantic_articles -> campo: content_hash" -ForegroundColor Gray
Write-Host "  Todos deben tener el mismo content_hash para el mismo artículo" -ForegroundColor Gray
Write-Host ""

Write-Host "=== Pruebas Completadas ===" -ForegroundColor Cyan
Write-Host ""
Write-Host "Para verificar completamente:" -ForegroundColor Yellow
Write-Host "1. Ejecuta análisis de sentimiento: POST $baseUrl/sentiment/analyze?source=El Tiempo" -ForegroundColor Gray
Write-Host "2. Ejecuta cálculo de impacto: POST $baseUrl/impact/calculate?source=El Tiempo" -ForegroundColor Gray
Write-Host "3. Verifica en MongoDB que los documentos tienen content_hash coincidentes" -ForegroundColor Gray

