package crawler

import (
	"fmt"
	"crawler/pkg/browser"

	"github.com/gocolly/colly/v2"
)

// BrowserClient define la interfaz común para diferentes tipos de browsers
type BrowserClient interface {
	Navigate(url string) error
	ExtractHTML() (string, error)
	ExtractLinks(selectors []string) ([]browser.LinkInfo, error)
	ExtractText(selector string) (string, error)
	ExtractTexts(selector string) ([]string, error)
	GetCurrentURL() string
	Close() error
}

// CollyBrowserWrapper envuelve Colly para implementar BrowserClient
type CollyBrowserWrapper struct {
	collector *colly.Collector
	html      string
	url       string
}

// RodBrowserWrapper envuelve Rod para implementar BrowserClient
type RodBrowserWrapper struct {
	client *browser.RodClient
}

// NewCollyBrowserWrapper crea un wrapper de Colly
func NewCollyBrowserWrapper(collector *colly.Collector) *CollyBrowserWrapper {
	return &CollyBrowserWrapper{
		collector: collector,
	}
}

// NewRodBrowserWrapper crea un wrapper de Rod
func NewRodBrowserWrapper(rodClient *browser.RodClient) *RodBrowserWrapper {
	return &RodBrowserWrapper{
		client: rodClient,
	}
}

// Implementación de BrowserClient para CollyBrowserWrapper
func (c *CollyBrowserWrapper) Navigate(url string) error {
	c.url = url
	c.html = ""
	c.collector.OnResponse(func(r *colly.Response) {
		c.html = string(r.Body)
		c.url = r.Request.URL.String()
	})
	return c.collector.Visit(url)
}

func (c *CollyBrowserWrapper) ExtractHTML() (string, error) {
	return c.html, nil
}

func (c *CollyBrowserWrapper) ExtractLinks(selectors []string) ([]browser.LinkInfo, error) {
	// Colly ya maneja esto con callbacks, esta implementación es para compatibilidad
	return nil, fmt.Errorf("ExtractLinks no implementado para Colly, usar callbacks")
}

func (c *CollyBrowserWrapper) ExtractText(selector string) (string, error) {
	// No implementado para Colly, usar goquery directamente
	return "", fmt.Errorf("ExtractText no implementado para Colly")
}

func (c *CollyBrowserWrapper) ExtractTexts(selector string) ([]string, error) {
	// No implementado para Colly
	return nil, fmt.Errorf("ExtractTexts no implementado para Colly")
}

func (c *CollyBrowserWrapper) GetCurrentURL() string {
	return c.url
}

func (c *CollyBrowserWrapper) Close() error {
	// Colly no necesita cierre explícito
	return nil
}

// Implementación de BrowserClient para RodBrowserWrapper
func (r *RodBrowserWrapper) Navigate(url string) error {
	return r.client.Navigate(url)
}

func (r *RodBrowserWrapper) ExtractHTML() (string, error) {
	return r.client.ExtractHTML()
}

func (r *RodBrowserWrapper) ExtractLinks(selectors []string) ([]browser.LinkInfo, error) {
	return r.client.ExtractLinks(selectors)
}

func (r *RodBrowserWrapper) ExtractText(selector string) (string, error) {
	return r.client.ExtractText(selector)
}

func (r *RodBrowserWrapper) ExtractTexts(selector string) ([]string, error) {
	return r.client.ExtractTexts(selector)
}

func (r *RodBrowserWrapper) GetCurrentURL() string {
	return r.client.GetCurrentURL()
}

func (r *RodBrowserWrapper) Close() error {
	return r.client.Close()
}
