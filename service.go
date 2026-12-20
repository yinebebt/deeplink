package deeplink

import (
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
)

// Service holds configuration, processors, and templates. Create with [New].
type Service struct {
	config       Config
	registry     *Registry
	clicks       *clickTracker
	skipPatterns []*regexp.Regexp
	templates    map[string]*template.Template
}

// New creates a Service. Store and BaseURL are required.
func New(cfg Config) (*Service, error) {
	cfg.defaults()

	if cfg.Store == nil {
		return nil, fmt.Errorf("deeplink: Store is required")
	}
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("deeplink: BaseURL is required")
	}

	patterns, err := compileSkipPatterns(cfg.SkipPaths)
	if err != nil {
		return nil, fmt.Errorf("deeplink: %w", err)
	}

	templates, err := loadTemplates(cfg.TemplateDir)
	if err != nil {
		return nil, fmt.Errorf("deeplink: %w", err)
	}

	return &Service{
		config:       cfg,
		registry:     NewRegistry(),
		clicks:       newClickTracker(cfg.Store, cfg.Logger, cfg.ClickBufferSize, cfg.ClickFlushInterval),
		skipPatterns: patterns,
		templates:    templates,
	}, nil
}

// Register adds a [Processor]. Panics if the type is already registered.
func (s *Service) Register(p Processor) {
	s.registry.Register(p)
}

// Config returns a copy of the service configuration.
func (s *Service) Config() Config {
	return s.config
}

// Types returns all registered processor type names.
func (s *Service) Types() []string {
	return s.registry.Types()
}

// Close releases resources held by the service.
// It drains any buffered click events and closes the HTTP transport.
func (s *Service) Close() error {
	s.clicks.stop()
	if t, ok := s.config.HTTPClient.Transport.(*http.Transport); ok {
		t.CloseIdleConnections()
	}
	return nil
}

// loadTemplates loads every *.html in dir, keyed by name without extension.
// link and preview serve every type; <type> serves only that type.
func loadTemplates(dir string) (map[string]*template.Template, error) {
	templates := map[string]*template.Template{}
	if dir == "" {
		return templates, nil
	}

	paths, err := filepath.Glob(filepath.Join(dir, "*.html"))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		tmpl, err := template.ParseFiles(path)
		if err != nil {
			return nil, err
		}
		templates[strings.TrimSuffix(filepath.Base(path), ".html")] = tmpl
	}
	return templates, nil
}
