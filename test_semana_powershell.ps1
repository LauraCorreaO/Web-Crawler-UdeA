# Script PowerShell para probar el crawler de Semana

$body = @{
    keyword = "investigadores de la universidad de antioquia"
    max_articles = 50
    profile = @{
        name = "Semana"
        allowed_domains = @("www.semana.com", "semana.com")
        base_url = "https://www.semana.com"
        search_url_template = "https://www.semana.com/buscador/?query={keyword}"
        article_link_selectors = @(
            "#resultdata a[href]",
            ".queryly_item_row a[href]",
            "h3.c-article__title a"
        )
        title_selectors = @(
            "h1.c-article_title",
            "h1.titulo",
            "h1",
            ".article-title"
        )
        date_selectors = @(
            "time",
            ".c-article__fecha",
            "span.published-at",
            "[datetime]"
        )
        body_selectors = @(
            "section.u-estructura__cuerpo",
            "div.c-cuerpo",
            ".article-body p",
            ".content p",
            "article p"
        )
        skip_patterns = @(
            "facebook",
            "twitter",
            "instagram",
            "youtube",
            "/buscador",
            "/tag/",
            "/tags/",
            "mailto:",
            "javascript:"
        )
        valid_sections = @(
            "/nacion/",
            "/mundo/",
            "/dinero/",
            "/opinion/",
            "/tecnologia/",
            "/salud/",
            "/educacion/"
        )
        require_keyword_match = $false
        max_articles = 50
        article_container = "body"
        max_pages = 10
        requires_js = $true
        js_wait_time = 5
    }
} | ConvertTo-Json -Depth 10

Invoke-RestMethod -Uri "http://localhost:8080/crawl/generic" `
    -Method POST `
    -ContentType "application/json" `
    -Body $body

