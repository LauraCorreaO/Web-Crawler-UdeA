#!/bin/bash
# Script para probar el crawler de Caracol usando curl

curl -X POST http://localhost:8080/crawl/generic \
  -H "Content-Type: application/json" \
  -d '{
    "keyword": "Universidad de Antioquia",
    "max_articles": 50,
    "profile": {
      "name": "Caracol",
      "allowed_domains": ["www.caracol.com.co", "caracol.com.co"],
      "base_url": "https://caracol.com.co",
      "search_url_template": "https://caracol.com.co/buscar/?query={keyword}",
      "article_link_selectors": [
        "#resultdata .queryly_item_row a[href]",
        "#resultdata a[href^=\"/\"]",
        ".queryly_item_row a[href]"
      ],
      "title_selectors": [
        "h1",
        ".article-title",
        ".title",
        ".queryly_item_title"
      ],
      "date_selectors": [
        "time",
        ".article-date",
        "[datetime]",
        ".published-date"
      ],
      "body_selectors": [
        "article p",
        ".article-body p",
        ".article-content p",
        ".content-body p",
        ".queryly_item_description"
      ],
      "skip_patterns": [
        "facebook",
        "twitter",
        "instagram",
        "youtube",
        "mailto:",
        "javascript:",
        "/buscar",
        "?rel=buscador"
      ],
      "valid_sections": [],
      "require_keyword_match": true,
      "max_articles": 50,
      "article_container": "body",
      "max_pages": 10,
      "requires_js": true,
      "js_wait_time": 5
    }
  }'

