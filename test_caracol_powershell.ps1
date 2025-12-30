# Script PowerShell para probar el crawler de Caracol

$body = @{
    keyword = "Universidad de Antioquia"
    max_articles = 50
    profile = @{
        name = "Caracol"
        allowed_domains = @("www.caracol.com.co", "caracol.com.co")
        base_url = "https://caracol.com.co"
        search_url_template = "https://caracol.com.co/buscar/?query={keyword}"
        article_link_selectors = @(
            "#resultdata .queryly_item_row a[href]",
            "#resultdata a[href^='/']",
            ".queryly_item_row a[href]"
        )
        title_selectors = @(
            "h1",
            ".article-title",
            ".title",
            ".queryly_item_title"
        )
        date_selectors = @(
            "time",
            ".article-date",
            "[datetime]",
            ".published-date"
        )
        body_selectors = @(
            "article p",
            ".article-body p",
            ".article-content p",
            ".content-body p",
            ".queryly_item_description"
        )
        skip_patterns = @(
            "facebook",
            "twitter",
            "instagram",
            "youtube",
            "mailto:",
            "javascript:",
            "/buscar?query=",
            "/buscar/"
        )
        valid_sections = @()
        require_keyword_match = $true
        max_articles = 50
        article_container = "body"
        max_pages = 10
        requires_js = $true
        js_wait_time = 5
    }
} | ConvertTo-Json -Depth 10

Write-Host "Enviando petición a Caracol..." -ForegroundColor Cyan
Write-Host ""

$response = Invoke-RestMethod -Uri "http://localhost:8080/crawl/generic" `
    -Method POST `
    -ContentType "application/json" `
    -Body $body

$response | ConvertTo-Json

Write-Host ""
Write-Host "Petición enviada. Revisa los logs del servidor para ver el progreso." -ForegroundColor Green

