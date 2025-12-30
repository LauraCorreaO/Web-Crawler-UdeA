package browser

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// RodClient es un cliente para hacer scraping con headless browser
type RodClient struct {
	browser *rod.Browser
	page    *rod.Page
	timeout time.Duration
	logger  Logger
}

// Logger interface para logging
type Logger interface {
	Info(msg string, args ...interface{})
	Error(msg string, err error, args ...interface{})
	Debug(msg string, args ...interface{})
}

// NewRodClient crea una nueva instancia del cliente Rod
func NewRodClient(timeout time.Duration, logger Logger) (*RodClient, error) {
	// Configurar launcher para descargar Chromium si no existe
	// Nota: Si Windows Defender bloquea leakless.exe, agrega una excepción para:
	// - C:\Users\LauraCorreaOchoa\AppData\Roaming\rod\
	// - C:\Users\LauraCorreaOchoa\AppData\Local\Temp\
	launcher := launcher.New().
		Headless(true).
		Set("disable-blink-features", "AutomationControlled").
		UserDataDir("")

	browserURL, err := launcher.Launch()
	if err != nil {
		return nil, fmt.Errorf("error lanzando browser: %w", err)
	}

	browser := rod.New().ControlURL(browserURL)
	if err := browser.Connect(); err != nil {
		return nil, fmt.Errorf("error conectando al browser: %w", err)
	}

	page, err := browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		browser.Close()
		return nil, fmt.Errorf("error creando página: %w", err)
	}

	return &RodClient{
		browser: browser,
		page:    page,
		timeout: timeout,
		logger:  logger,
	}, nil
}

// Navigate navega a una URL y espera a que se cargue
func (r *RodClient) Navigate(url string) error {
	r.logger.Debug("Navegando con Rod", "url", url)

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	err := r.page.Context(ctx).Navigate(url)
	if err != nil {
		return fmt.Errorf("error navegando a %s: %w", url, err)
	}

	// Esperar a que la página se cargue completamente
	err = r.page.WaitLoad()
	if err != nil {
		return fmt.Errorf("error esperando carga de página: %w", err)
	}

	return nil
}

// WaitForSelector espera a que aparezca un selector en la página
func (r *RodClient) WaitForSelector(selector string, waitTime time.Duration) error {
	r.logger.Debug("Esperando selector", "selector", selector, "timeout", waitTime)

	ctx, cancel := context.WithTimeout(context.Background(), waitTime)
	defer cancel()

	_, err := r.page.Context(ctx).Element(selector)
	if err != nil {
		return fmt.Errorf("selector %s no encontrado después de %v: %w", selector, waitTime, err)
	}

	return nil
}

// WaitForStable espera a que la página esté estable (sin cambios por un tiempo)
func (r *RodClient) WaitForStable(waitTime time.Duration) error {
	r.logger.Debug("Esperando estabilidad de página", "timeout", waitTime)

	ctx, cancel := context.WithTimeout(context.Background(), waitTime)
	defer cancel()

	err := r.page.Context(ctx).WaitStable(waitTime)
	if err != nil {
		return fmt.Errorf("página no se estabilizó: %w", err)
	}

	return nil
}

// ExtractHTML extrae el HTML completo de la página
func (r *RodClient) ExtractHTML() (string, error) {
	html, err := r.page.HTML()
	if err != nil {
		return "", fmt.Errorf("error extrayendo HTML: %w", err)
	}
	return html, nil
}

// ExtractLinks extrae enlaces usando selectores CSS
func (r *RodClient) ExtractLinks(selectors []string) ([]LinkInfo, error) {
	var links []LinkInfo
	seenURLs := make(map[string]bool) // Para evitar duplicados

	for _, selector := range selectors {
		elements, err := r.page.Elements(selector)
		if err != nil {
			r.logger.Debug("Selector no encontró elementos", "selector", selector)
			continue
		}

		for _, elem := range elements {
			href, err := elem.Attribute("href")
			if err != nil || href == nil || *href == "" {
				continue
			}

			// Normalizar URL para evitar duplicados
			normalizedURL := strings.TrimSpace(*href)
			if normalizedURL == "" || normalizedURL == "#" {
				continue
			}

			// Evitar duplicados
			if seenURLs[normalizedURL] {
				continue
			}
			seenURLs[normalizedURL] = true

			text, _ := elem.Text()
			links = append(links, LinkInfo{
				URL:  normalizedURL,
				Text: strings.TrimSpace(text),
			})
		}

		if len(links) > 0 {
			break // Si encontramos enlaces con este selector, no probar los demás
		}
	}

	return links, nil
}

// ExtractText extrae texto usando un selector con timeout
func (r *RodClient) ExtractText(selector string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	elem, err := r.page.Context(ctx).Element(selector)
	if err != nil {
		return "", fmt.Errorf("selector %s no encontrado: %w", selector, err)
	}

	text, err := elem.Text()
	if err != nil {
		return "", fmt.Errorf("error extrayendo texto: %w", err)
	}

	return strings.TrimSpace(text), nil
}

// ExtractTexts extrae múltiples textos usando un selector (para párrafos, etc.) con timeout
func (r *RodClient) ExtractTexts(selector string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	elements, err := r.page.Context(ctx).Elements(selector)
	if err != nil {
		// Si no se encuentran elementos, retornar array vacío en lugar de error
		// Esto permite que el código intente con otros selectores
		return []string{}, nil
	}

	var texts []string
	for _, elem := range elements {
		text, err := elem.Text()
		if err != nil {
			continue
		}
		trimmed := strings.TrimSpace(text)
		if trimmed != "" {
			texts = append(texts, trimmed)
		}
	}

	return texts, nil
}

// GetCurrentURL obtiene la URL actual de la página
func (r *RodClient) GetCurrentURL() string {
	return r.page.MustInfo().URL
}

// ScrollPage hace scroll en la página para cargar contenido lazy-loaded
func (r *RodClient) ScrollPage(times int, waitBetween time.Duration) error {
	r.logger.Debug("Haciendo scroll en la página", "times", times, "wait_between", waitBetween)

	for i := 0; i < times; i++ {
		// Hacer scroll hacia abajo usando una función
		_, err := r.page.Eval(`() => { window.scrollTo(0, document.body.scrollHeight); return window.scrollY; }`)
		if err != nil {
			r.logger.Debug("Error haciendo scroll en página", "error", err)
			// Continuar aunque haya error
		}

		// Esperar entre scrolls para que se cargue el contenido
		if waitBetween > 0 {
			time.Sleep(waitBetween)
		}

		// Esperar a que la página se estabilice
		r.page.WaitStable(500 * time.Millisecond)
	}

	return nil
}

// ScrollElement hace scroll dentro de un elemento específico
func (r *RodClient) ScrollElement(selector string, times int, waitBetween time.Duration) error {
	r.logger.Debug("Haciendo scroll en elemento", "selector", selector, "times", times, "wait_between", waitBetween)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	elem, err := r.page.Context(ctx).Element(selector)
	if err != nil {
		return fmt.Errorf("elemento %s no encontrado: %w", selector, err)
	}

	for i := 0; i < times; i++ {
		// Hacer scroll dentro del elemento usando JavaScript correcto
		// Usar una función que retorne el valor en lugar de asignar directamente
		_, err := elem.Eval(`() => { this.scrollTop = this.scrollHeight; return this.scrollTop; }`)
		if err != nil {
			r.logger.Debug("Error haciendo scroll en elemento", "error", err, "selector", selector)
			// Continuar aunque haya error
		}

		// Esperar entre scrolls
		if waitBetween > 0 {
			time.Sleep(waitBetween)
		}

		// Esperar a que se estabilice
		r.page.WaitStable(500 * time.Millisecond)
	}

	return nil
}

// ClickButton hace clic en un botón usando un selector
func (r *RodClient) ClickButton(selector string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	elem, err := r.page.Context(ctx).Element(selector)
	if err != nil {
		return fmt.Errorf("botón %s no encontrado: %w", selector, err)
	}

	if err := elem.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("error haciendo clic en botón %s: %w", selector, err)
	}

	return nil
}

// ClickButtonIfExists hace clic en un botón si existe, retorna true si se hizo clic
func (r *RodClient) ClickButtonIfExists(selector string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	elem, err := r.page.Context(ctx).Element(selector)
	if err != nil {
		return false, nil // Botón no existe, no es un error
	}

	if err := elem.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return false, fmt.Errorf("error haciendo clic en botón %s: %w", selector, err)
	}

	return true, nil
}

// ClickPaginationButtonByText busca y hace clic en un botón de paginación por su texto dentro de un contenedor
func (r *RodClient) ClickPaginationButtonByText(containerSelector, buttonText string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	jsCode := fmt.Sprintf(`
		() => {
			const container = document.querySelector('%s');
			if (!container) return false;
			const buttons = Array.from(container.querySelectorAll('button'));
			const searchText = '%s'.trim().toLowerCase();
			const button = buttons.find(btn => {
				const btnText = (btn.textContent || btn.innerText || '').trim().toLowerCase();
				return (btnText === searchText || 
				        btnText.includes(searchText) || 
				        searchText.includes(btnText) ||
				        (searchText === '>' && (btnText === '>' || btnText === '&gt;'))) && 
				       !btn.disabled;
			});
			if (button) {
				button.click();
				return true;
			}
			return false;
		}
	`, containerSelector, buttonText)

	result, err := r.page.Context(ctx).Eval(jsCode)
	if err != nil {
		return false, fmt.Errorf("error ejecutando JavaScript: %w", err)
	}

	if result != nil && result.Value.Bool() {
		return true, nil
	}

	return false, nil
}

// ClickPaginationLinkByText busca y hace clic en un enlace de paginación por su texto dentro de un contenedor
func (r *RodClient) ClickPaginationLinkByText(containerSelector, linkText string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Determinar si el selector ya apunta directamente a enlaces (ej: "a.next_btn") o es un contenedor
	isDirectLinkSelector := strings.HasPrefix(strings.TrimSpace(containerSelector), "a") ||
		strings.Contains(containerSelector, " a") ||
		strings.Contains(containerSelector, ", a")

	var jsCode string
	if isDirectLinkSelector {
		// Selector directo a enlaces, buscar directamente
		jsCode = fmt.Sprintf(`
			() => {
				const links = Array.from(document.querySelectorAll('%s'));
				const searchText = '%s'.trim().toLowerCase();
				const link = links.find(a => {
					const linkText = (a.textContent || a.innerText || '').trim().toLowerCase();
					return linkText === searchText || linkText.includes(searchText);
				});
				if (link) {
					link.click();
					return true;
				}
				return false;
			}
		`, containerSelector, linkText)
	} else {
		// Contenedor, buscar enlaces dentro del contenedor
		jsCode = fmt.Sprintf(`
			() => {
				const container = document.querySelector('%s');
				if (!container) return false;
				const links = Array.from(container.querySelectorAll('a'));
				const searchText = '%s'.trim().toLowerCase();
				const link = links.find(a => {
					const linkText = (a.textContent || a.innerText || '').trim().toLowerCase();
					return linkText === searchText || linkText.includes(searchText);
				});
				if (link) {
					link.click();
					return true;
				}
				return false;
			}
		`, containerSelector, linkText)
	}

	result, err := r.page.Context(ctx).Eval(jsCode)
	if err != nil {
		return false, fmt.Errorf("error ejecutando JavaScript: %w", err)
	}

	if result != nil && result.Value.Bool() {
		return true, nil
	}

	return false, nil
}

// Close cierra el navegador
func (r *RodClient) Close() error {
	if r.browser != nil {
		return r.browser.Close()
	}
	return nil
}

// LinkInfo contiene información de un enlace extraído
type LinkInfo struct {
	URL  string
	Text string
}

// PaginationInfo contiene información de un elemento de paginación (enlace o botón)
type PaginationInfo struct {
	Text     string
	URL      string  // Para enlaces
	Selector string  // Para botones, guardamos el selector
	IsButton bool    // Indica si es un botón o un enlace
	OnClick  *string // Para enlaces con onclick (opcional, nil para casos normales)
}

// ExtractPaginationElements extrae elementos de paginación (tanto enlaces <a> como botones <button>)
func (r *RodClient) ExtractPaginationElements(selector string) ([]PaginationInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var paginationElements []PaginationInfo

	// Construir selectores para enlaces y botones dentro del contenedor
	linkSelector := strings.TrimSpace(selector) + " a"
	buttonSelector := strings.TrimSpace(selector) + " button"

	// Buscar enlaces <a>
	elements, err := r.page.Context(ctx).Elements(linkSelector)
	if err == nil {
		for _, elem := range elements {
			href, _ := elem.Attribute("href")
			onclick, _ := elem.Attribute("onclick")

			// Aceptar enlaces con href válido O con onclick (para casos como Semana)
			hasValidHref := href != nil && *href != "" && *href != "#"
			hasOnClick := onclick != nil && *onclick != ""

			if hasValidHref || hasOnClick {
				text, _ := elem.Text()
				text = strings.TrimSpace(text)
				if text != "" {
					url := ""
					var onClickPtr *string

					if hasValidHref {
						url = strings.TrimSpace(*href)
					} else {
						// Para enlaces con onclick, usar href="#" como marcador
						url = "#"
					}

					if hasOnClick {
						onClickPtr = onclick
					}

					paginationElements = append(paginationElements, PaginationInfo{
						Text:     text,
						URL:      url,
						IsButton: false,
						OnClick:  onClickPtr,
					})
				}
			}
		}
	}

	// Buscar botones <button>
	buttonElements, err := r.page.Context(ctx).Elements(buttonSelector)
	if err == nil {
		for _, elem := range buttonElements {
			// Obtener texto del botón
			text, err := elem.Text()
			if err != nil {
				continue
			}
			text = strings.TrimSpace(text)
			if text == "" {
				continue
			}

			// Verificar si el botón está deshabilitado
			disabled, _ := elem.Attribute("disabled")
			if disabled != nil && *disabled != "" {
				continue // Saltar botones deshabilitados
			}

			// Para botones, guardamos el texto y usaremos ClickPaginationButtonByText
			paginationElements = append(paginationElements, PaginationInfo{
				Text:     text,
				IsButton: true,
			})
		}
	}

	return paginationElements, nil
}
