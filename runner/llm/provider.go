package llm

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/client"
)

// ErrSettings is wrapped by every error about a provider's settings. The
// messages are for the person who wrote them and never quote the key.
var ErrSettings = errors.New("invalid model provider settings")

// Providers a gateway can call. Each serves Anthropic's Messages API, the
// one format the agent speaks, so choosing another is configuration and
// needs no translation.
const (
	ProviderAnthropic  = "anthropic"
	ProviderOpenRouter = "openrouter"
	ProviderDeepSeek   = "deepseek"
	ProviderKimi       = "kimi"
	ProviderOllama     = "ollama"
	// ProviderCustom is any other server of the Messages API (LM Studio,
	// vLLM, a proxy): its address, models and prices are all given.
	ProviderCustom = "custom"
)

// maxModelName bounds a model's ID, as llm_calls.model does.
const maxModelName = 100

// maxPrice bounds a price, in USD per million tokens: far above any model's,
// so that a typing error cannot overflow a run's cost.
const maxPrice = 10_000

// preset is what is known about a provider before anyone configures it.
type preset struct {
	baseURL string
	// models are the defaults by purpose; nil means the user names them.
	models map[string]string
	prices map[string]Model
	// key stands in for a missing API key; "" means one is required.
	key string
	// free prices every model at zero: it runs on the user's own machine.
	free bool
	// reportsCost means each reply says what it cost (usage.cost).
	reportsCost bool
	// structured means the provider enforces output_config.format. The
	// others ignore it, so the schema goes into the prompt (Provider.Structured).
	structured bool
	// quick turns the model's thinking off unless a request asks for it. On
	// one laptop's graphics card it was most of every step's time: 23 to 35
	// seconds with it, 4 to 5 without.
	quick bool
}

// noKey is sent to servers that need no key: the SDK requires one.
const noKey = "none"

var presets = map[string]preset{
	ProviderAnthropic:  {baseURL: "https://api.anthropic.com", models: PurposeModels, prices: Models, structured: true},
	ProviderOpenRouter: {baseURL: "https://openrouter.ai/api", reportsCost: true},
	ProviderDeepSeek:   {baseURL: "https://api.deepseek.com/anthropic", models: deepSeekModels, prices: deepSeekPrices},
	ProviderKimi:       {baseURL: "https://api.moonshot.ai/anthropic"},
	ProviderOllama:     {baseURL: "http://localhost:11434", key: noKey, free: true, quick: true},
	ProviderCustom:     {key: noKey},
}

// ProviderNames lists the providers, sorted.
func ProviderNames() []string { return slices.Sorted(maps.Keys(presets)) }

// TokenPrice is what a user says a model costs, in USD per million tokens.
type TokenPrice struct {
	Input, Output decimal.Decimal
	// CacheRead is the price of cached input; nil means Input.
	CacheRead *decimal.Decimal
}

// model is t as the price table has it. Cache writes cost what input does.
func (t TokenPrice) model() Model {
	read := t.Input
	if t.CacheRead != nil {
		read = *t.CacheRead
	}
	return flat(t.Input, read, t.Output)
}

// Settings choose a provider and its models, as a user writes them.
type Settings struct {
	// Provider is one of ProviderNames; "" means ProviderAnthropic.
	Provider string
	// BaseURL replaces the provider's address; required for ProviderCustom.
	BaseURL string
	// Key is the API key. Local servers need none.
	Key string
	// Model is used for every purpose Models does not name; "" means the
	// provider's defaults, when it has any.
	Model string
	// Models is the model by purpose (LLMPurpose).
	Models map[string]string
	// Prices are the models' prices, for those August does not know.
	Prices map[string]TokenPrice
}

// Provider is a checked choice of provider: where to send requests, the
// model for each purpose, and what each costs.
type Provider struct {
	// Name is one of ProviderNames.
	Name string
	// BaseURL is what "/v1/messages" is appended to.
	BaseURL *url.URL
	// Models is the model for each purpose. A gateway forwards to these only.
	Models map[string]string
	// Structured means replies follow output_config.format.
	Structured bool

	quick bool
	key   string
	// prices holds each of Models; a missing one is priced by the reply.
	prices   map[string]Model
	settings Settings
}

// NewProvider checks s. Every model it uses has a known price, or a
// provider that reports each reply's cost: the run budget depends on it.
func NewProvider(s Settings) (*Provider, error) {
	if s.Provider == "" {
		s.Provider = ProviderAnthropic
	}
	pre, ok := presets[s.Provider]
	if !ok {
		return nil, fmt.Errorf("%w: provider %q is not one of %s", ErrSettings, s.Provider, strings.Join(ProviderNames(), ", "))
	}
	p := &Provider{Name: s.Provider, Structured: pre.structured, quick: pre.quick, key: s.Key, settings: s}
	if p.key == "" {
		p.key = pre.key
	}
	if p.key == "" {
		return nil, fmt.Errorf("%w: %s needs an API key", ErrSettings, s.Provider)
	}
	var err error
	if p.BaseURL, err = baseURL(s, pre); err != nil {
		return nil, err
	}
	if p.Models, err = pickModels(s, pre); err != nil {
		return nil, err
	}
	if p.prices, err = pickPrices(s, pre, p.Models); err != nil {
		return nil, err
	}
	return p, nil
}

// baseURL is the provider's address: s's, else the preset's.
func baseURL(s Settings, pre preset) (*url.URL, error) {
	raw := s.BaseURL
	if raw == "" {
		raw = pre.baseURL
	}
	if raw == "" {
		return nil, fmt.Errorf("%w: a %s provider needs a base URL", ErrSettings, s.Provider)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%w: the base URL must be http(s)://host[:port][/path], without credentials or a query", ErrSettings)
	}
	// Clients append /v1/messages, and many docs show the address with /v1.
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/v1")
	return u, nil
}

// pickModels is the model for each purpose.
func pickModels(s Settings, pre preset) (map[string]string, error) {
	for purpose := range s.Models {
		if _, ok := PurposeModels[purpose]; !ok {
			return nil, fmt.Errorf("%w: %q is not a purpose (%s)", ErrSettings, purpose, strings.Join(Purposes(), ", "))
		}
	}
	models := make(map[string]string, len(PurposeModels))
	for _, purpose := range Purposes() {
		m := s.Models[purpose]
		if m == "" {
			m = s.Model
		}
		if m == "" {
			m = pre.models[purpose]
		}
		if m == "" {
			return nil, fmt.Errorf("%w: name the %s model for %s", ErrSettings, s.Provider, purpose)
		}
		if len(m) > maxModelName || strings.ContainsFunc(m, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) {
			return nil, fmt.Errorf("%w: a model's name has at most %d characters and no spaces", ErrSettings, maxModelName)
		}
		models[purpose] = m
	}
	return models, nil
}

// pickPrices is the price of each model in use: the user's, else the known one.
func pickPrices(s Settings, pre preset, models map[string]string) (map[string]Model, error) {
	for m, t := range s.Prices {
		p := t.model()
		for _, usd := range []decimal.Decimal{p.Input, p.CacheRead, p.Output} {
			if usd.IsNegative() || usd.GreaterThan(decimal.NewFromInt(maxPrice)) {
				return nil, fmt.Errorf("%w: the price of %q must be 0 to %d USD per million tokens", ErrSettings, m, maxPrice)
			}
		}
	}
	prices := map[string]Model{}
	for _, m := range models {
		known, ok := pre.prices[m]
		switch t, given := s.Prices[m]; {
		case given:
			prices[m] = t.model()
		case ok:
			prices[m] = known
		case pre.free:
			prices[m] = Model{}
		case !pre.reportsCost:
			return nil, fmt.Errorf("%w: August does not know what %q costs; give its price per million tokens (0 if it is free)", ErrSettings, m)
		}
	}
	return prices, nil
}

// Purposes lists what model calls are for (LLMPurpose), sorted.
func Purposes() []string { return slices.Sorted(maps.Keys(PurposeModels)) }

// ClientModels is the model for each purpose as the runner protocol names them.
func (p *Provider) ClientModels() client.LLMModels {
	m := p.Models
	return client.LLMModels{Explore: m["explore"], Heal: m["heal"], Judge: m["judge"], Triage: m["triage"]}
}

// Settings returns what p was made from.
func (p *Provider) Settings() Settings { return p.settings }

// dockerHost is the Docker host's name inside a container.
const dockerHost = "host.docker.internal"

// ForSandbox is p as a container in a sandbox reaches it. The sandbox's
// proxy dials public addresses on the usual ports; a server on this machine
// or its network (plain http, such as Ollama) or on another port must be
// named. private is then its host:port, for docker.Options.DevGateway;
// otherwise it is "".
func (p *Provider) ForSandbox() (sandboxed *Provider, private string, err error) {
	host, port := p.BaseURL.Hostname(), p.BaseURL.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[p.BaseURL.Scheme]
	}
	if p.BaseURL.Scheme == "https" && port == "443" {
		return p, "", nil
	}
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
		host = dockerHost
	}
	private = net.JoinHostPort(host, port)
	s := p.settings
	s.BaseURL = p.BaseURL.Scheme + "://" + private + p.BaseURL.Path
	sandboxed, err = NewProvider(s)
	return sandboxed, private, err
}
