// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alibaba/open-code-review/internal/llm"
)

type tuiStep int

const (
	stepProvider tuiStep = iota
	stepModel
	stepAPIKey
)

type providerTab int

const (
	tabOfficial providerTab = iota
	tabCustom
	tabManual
	tabCount // sentinel — must remain last
)

type customProviderStep int

const (
	cpStepName customProviderStep = iota
	cpStepProtocol
	cpStepBaseURL
	cpStepAPIKey
	cpStepAuthHeader
)

type manualStep int

const (
	manualStepURL manualStep = iota
	manualStepProtocol
	manualStepModel
	manualStepAuthToken
	manualStepAuthHeader
)

// cpProtocols lists the protocol options offered in the Custom provider form.
// Using the canonical names from protocol.go means whatever the user picks
// flows through resolver normalization unchanged and is written to config
// verbatim.
var cpProtocols = []string{
	llm.ProtocolAnthropic,
	llm.ProtocolOpenAIChatCompletions,
	llm.ProtocolOpenAIResponses,
	llm.ProtocolAnthropicBedrock,
}

// manualProtocols lists the protocol options offered in the Manual form, which
// writes llm.url and llm.auth_token. Bedrock is deliberately absent: that block
// holds no region or profile, and bedrock uses neither the url nor the token it
// does hold, so the resolver rejects the combination outright.
var manualProtocols = []string{
	llm.ProtocolAnthropic,
	llm.ProtocolOpenAIChatCompletions,
	llm.ProtocolOpenAIResponses,
}

type customProviderListItem struct {
	name  string
	entry ProviderEntry
}

type providerTUIResult struct {
	provider         string
	model            string
	models           []string
	apiKey           string
	isCustom         bool
	isEdit           bool
	editTargetName   string
	isManual         bool
	url              string
	protocol         string
	authHeader       string
	sessionModelPick map[string]string
}

// resolvedModel returns the model to persist, falling back to the in-session pick
// for the provider being finalized when result.model is empty.
func (r providerTUIResult) resolvedModel() string {
	if r.model != "" {
		return r.model
	}
	if r.sessionModelPick != nil {
		if pick, ok := r.sessionModelPick[r.provider]; ok && pick != "" {
			return pick
		}
	}
	return ""
}

func (m providerTUIModel) sessionModelPickFor(providerName string) string {
	if providerName == "" || m.sessionModelPick == nil {
		return ""
	}
	return m.sessionModelPick[providerName]
}

func (m providerTUIModel) sessionModelPickSnapshot() map[string]string {
	if len(m.sessionModelPick) == 0 {
		return nil
	}
	out := make(map[string]string, len(m.sessionModelPick))
	maps.Copy(out, m.sessionModelPick)
	return out
}

type providerTUIModel struct {
	step   tuiStep
	width  int
	height int

	activeTab providerTab

	// --- tab: official ---
	providers   []llm.Provider
	officialIdx int

	// --- tab: custom ---
	customProviders []customProviderListItem
	customIdx       int
	creatingCustom  bool
	editingCustom   bool
	editTargetName  string
	cpStep          customProviderStep
	cpProtocolIdx   int
	cpNameInput     textinput.Model
	cpURLInput      textinput.Model
	cpAuthInput     textinput.Model

	// --- tab: manual ---
	inManualForm          bool
	manualStep            manualStep
	manualProtocolIdx     int
	manualURLInput        textinput.Model
	manualModelInput      textinput.Model
	manualAuthHeaderInput textinput.Model
	manualTokenInput      textinput.Model
	manualTokenMasked     bool
	manualTokenOriginal   string

	// --- shared model/api-key steps (official + existing custom) ---
	modelIdx    int
	customModel bool
	modelInput  textinput.Model

	apiKeyInput    textinput.Model
	apiKeyMasked   bool
	apiKeyOriginal string

	existingCfg    *Config
	configPath     string
	confirmed      bool
	cancelled      bool
	formError      string
	savedInSession bool
	// sessionModelPick remembers model choices per provider during a wizard run
	// without persisting inactive-provider selections to disk.
	sessionModelPick map[string]string

	// --- delete confirmation ---
	confirmingDelete      bool
	deleteTargetIdx       int
	deleteTargetName      string
	deletedProviders      []string
	confirmingDeleteModel bool
	deleteModelName       string
}

// cpProtocolIndex maps a protocol string (canonical name or legacy alias) to
// its index in cpProtocols. Unknown / empty values default to the OpenAI Chat
// Completions entry (index 1) to preserve legacy behavior where any non-anthropic
// protocol was treated as OpenAI.
// cpAmbientProtocol reports whether the protocol selected in the Custom form
// authenticates from the environment rather than from a stored credential. Such
// a provider has no url, no api key and no auth header to collect, so the form
// ends at the protocol step instead of walking three fields that would be
// written as dead config.
func (m providerTUIModel) cpAmbientProtocol() bool {
	return cpProtocols[m.cpProtocolIdx] == llm.ProtocolAnthropicBedrock
}

func cpProtocolIndex(protocol string) int {
	return protocolIndexIn(cpProtocols, protocol)
}

// manualProtocolIndex is cpProtocolIndex for the Manual form's shorter list. A
// config that names bedrock in llm.protocol is unusable there and lands on the
// default rather than an out-of-range index; the resolver reports why.
func manualProtocolIndex(protocol string) int {
	return protocolIndexIn(manualProtocols, protocol)
}

func protocolIndexIn(list []string, protocol string) int {
	normalized := llm.NormalizeProtocol(protocol)
	for i, p := range list {
		if p == normalized {
			return i
		}
	}
	return 1
}

func (m providerTUIModel) validateCustomProviderName(name string) error {
	if name == "" {
		return fmt.Errorf("Provider name is required")
	}
	if err := m.existingCfg.validateProviderName(name); err != nil {
		return err
	}
	if preset, reserved := llm.LookupProvider(name); reserved {
		return fmt.Errorf("Provider name %q is reserved for built-in provider %q; choose a different custom provider name", name, preset.Name)
	}
	// Keeping an exact legacy key is an edit, even if a case variant exists.
	if m.existingCfg == nil || (m.editingCustom && name == m.editTargetName) {
		return nil
	}
	var matches []string
	for key := range m.existingCfg.CustomProviders {
		if m.editingCustom && key == m.editTargetName {
			continue
		}
		if strings.EqualFold(key, name) {
			matches = append(matches, key)
		}
	}
	if len(matches) > 0 {
		sort.Strings(matches)
		return fmt.Errorf("Provider name %q conflicts with existing custom providers %q; choose a different name", name, matches)
	}
	return nil
}

func (m providerTUIModel) customProviderActiveModel(cp customProviderListItem) string {
	if m.existingCfg == nil || !m.existingCfg.isActiveCustomProvider(cp.name) {
		return ""
	}
	entry := m.customProviderEntry(cp.name, cp.entry)
	return activeModelForProvider(m.existingCfg, cp.name, entry)
}

func (m providerTUIModel) isActivePreset(name string) bool {
	if m.existingCfg == nil {
		return false
	}
	preset, ok := llm.LookupProvider(m.existingCfg.Provider)
	return ok && preset.Name == name
}

func (m providerTUIModel) officialProviderActiveModel(p llm.Provider) string {
	if !m.isActivePreset(p.Name) {
		return ""
	}
	key, err := m.existingCfg.providerKey(m.existingCfg.Provider)
	if err != nil {
		return ""
	}
	return activeModelForProvider(m.existingCfg, key, m.existingCfg.Providers[key])
}

func collectCustomProviders(cfg *Config) []customProviderListItem {
	if cfg == nil || cfg.CustomProviders == nil {
		return nil
	}
	var out []customProviderListItem
	for name, entry := range cfg.CustomProviders {
		out = append(out, customProviderListItem{name: name, entry: entry})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

func newProviderTUI(cfg *Config, configPath string) providerTUIModel {
	providers := llm.ListProviders()
	sort.SliceStable(providers, func(i, j int) bool {
		left := strings.ToLower(providers[i].DisplayName)
		right := strings.ToLower(providers[j].DisplayName)
		if left == right {
			return providers[i].Name < providers[j].Name
		}
		return left < right
	})

	mi := textinput.New()
	mi.Placeholder = "enter model name"
	mi.SetWidth(50)

	ai := textinput.New()
	ai.Placeholder = "paste your API key here"
	ai.SetWidth(50)
	ai.EchoMode = textinput.EchoPassword
	ai.EchoCharacter = '*'

	cpName := textinput.New()
	cpName.Placeholder = "provider name (e.g. my-llm)"
	cpName.SetWidth(40)

	cpURL := textinput.New()
	cpURL.Placeholder = "enter your API base URL"
	cpURL.SetWidth(50)

	cpAuth := textinput.New()
	cpAuth.Placeholder = "optional, leave empty for default (Authorization)"
	cpAuth.SetWidth(55)

	manualURL := textinput.New()
	manualURL.Placeholder = "enter your API base URL"
	manualURL.SetWidth(50)

	manualModel := textinput.New()
	manualModel.Placeholder = "enter model name"
	manualModel.SetWidth(40)

	manualAuthHeader := textinput.New()
	manualAuthHeader.Placeholder = "optional, leave empty for default (Authorization)"
	manualAuthHeader.SetWidth(55)

	manualToken := textinput.New()
	manualToken.Placeholder = "enter your auth token"
	manualToken.SetWidth(50)
	manualToken.EchoMode = textinput.EchoPassword
	manualToken.EchoCharacter = '*'

	m := providerTUIModel{
		providers:             providers,
		existingCfg:           cfg,
		modelInput:            mi,
		apiKeyInput:           ai,
		cpNameInput:           cpName,
		cpURLInput:            cpURL,
		cpAuthInput:           cpAuth,
		manualURLInput:        manualURL,
		manualModelInput:      manualModel,
		manualAuthHeaderInput: manualAuthHeader,
		manualTokenInput:      manualToken,
		width:                 80,
		height:                24,
		activeTab:             tabOfficial,
		customProviders:       collectCustomProviders(cfg),
		configPath:            configPath,
	}

	active, err := cfg.providerKey(cfg.Provider)
	if err != nil {
		m.formError = err.Error()
	}
	providerFound := false
	if active != "" || err != nil {
		for i, p := range providers {
			if m.isActivePreset(p.Name) {
				m.officialIdx = i
				providerFound = true
				break
			}
		}

		if !providerFound {
			m.activeTab = tabCustom
			m.customIdx = len(m.customProviders) // default to "Add" option
			for i, cp := range m.customProviders {
				if cp.name == active {
					m.customIdx = i
					break
				}
			}
		}
	}

	if providerFound && err == nil {
		if entry, ok := cfg.Providers[active]; ok && entry.Model != "" {
			selected := providers[m.officialIdx]
			found := false
			for i, model := range selected.Models {
				if model == entry.Model {
					m.modelIdx = i
					found = true
					break
				}
			}
			if !found {
				m.modelIdx = len(selected.Models)
				m.modelInput.SetValue(entry.Model)
			}
		}

		if entry, ok := cfg.Providers[active]; ok && entry.APIKey != "" {
			m.apiKeyOriginal = entry.APIKey
			m.apiKeyMasked = true
		}
	}

	if active == "" && err == nil && cfg.Llm.URL != "" {
		m.activeTab = tabManual
	}
	// Intentionally do not auto-switch activeTab to tabCustom when only custom
	// providers exist — leave the cursor on Official so users navigate
	// explicitly via Tab/Right.

	if cfg.Llm.URL != "" {
		m.manualURLInput.SetValue(cfg.Llm.URL)
		m.manualModelInput.SetValue(cfg.Llm.Model)
		m.manualAuthHeaderInput.SetValue(cfg.Llm.AuthHeader)
		if cfg.Llm.AuthToken != "" {
			m.manualTokenOriginal = cfg.Llm.AuthToken
			m.manualTokenMasked = true
			m.manualTokenInput.SetValue(maskedSecretPlaceholder())
		}
		// Manual tab protocol: prefer cfg.Llm.Protocol (canonical, covers all three
		// protocols including openai-responses); fall back to use_anthropic for
		// configs written before llm.protocol existed.
		if cfg.Llm.Protocol != "" {
			m.manualProtocolIdx = manualProtocolIndex(cfg.Llm.Protocol)
		} else if cfg.Llm.UseAnthropic == nil || *cfg.Llm.UseAnthropic {
			m.manualProtocolIdx = 0 // anthropic
		} else {
			m.manualProtocolIdx = 1 // openai
		}
	}

	return m
}

func (m providerTUIModel) Init() tea.Cmd {
	return nil
}

func (m providerTUIModel) currentProvider() llm.Provider {
	if m.activeTab != tabOfficial || m.officialIdx >= len(m.providers) {
		return llm.Provider{}
	}
	return m.providers[m.officialIdx]
}

// The registry has one row per preset. Retain the active spelling when it
// disambiguates two saved keys belonging to the same row.
func (m providerTUIModel) officialProviderKey() (string, error) {
	name := m.currentProvider().Name
	if m.existingCfg == nil {
		return name, nil
	}
	if m.isActivePreset(name) {
		name = m.existingCfg.Provider
	}
	return m.existingCfg.providerKey(name)
}

func (m providerTUIModel) selectedCustomProvider() (customProviderListItem, bool) {
	if m.activeTab != tabCustom || m.customIdx >= len(m.customProviders) {
		return customProviderListItem{}, false
	}
	return m.customProviders[m.customIdx], true
}

func (m providerTUIModel) modelProviderName() string {
	if m.activeTab == tabCustom {
		if cp, ok := m.selectedCustomProvider(); ok {
			return cp.name + " (custom)"
		}
	}
	provider := m.currentProvider()
	if provider.DisplayName != "" {
		return provider.DisplayName
	}
	return provider.Name
}

func isUserAddedOfficialModelName(name, providerName string, registryModels []string, cfg *Config) bool {
	if providerName == "" || cfg == nil {
		return false
	}
	if llm.ModelListContains(registryModels, name) {
		return false
	}
	entry, ok := cfg.Providers[providerName]
	if !ok {
		return false
	}
	return llm.ModelListContains(entry.Models, name)
}

func registryModelsForProvider(name string, fallback []string) []string {
	if preset, ok := llm.LookupProvider(name); ok {
		return append([]string(nil), preset.Models...)
	}
	if len(fallback) == 0 {
		return nil
	}
	return append([]string(nil), fallback...)
}

func applyModelDeleteToEntry(entry ProviderEntry, name string) ProviderEntry {
	entry.Models = removeModels(entry.Models, []string{name})
	if entry.Model == name {
		entry.Model = ""
	}
	return entry
}

func clearCfgActiveModelIfDeleted(cfg *Config, providerName, name string) {
	if cfg != nil && cfg.isActiveProvider(providerName) && cfg.Model == name {
		cfg.Model = ""
	}
}

func rollbackCfgActiveModel(cfg *Config, providerName, prevModel string) {
	if cfg != nil && cfg.isActiveProvider(providerName) {
		cfg.Model = prevModel
	}
}

func (m *modelTUIModel) rollbackModelDelete(prevEntry ProviderEntry, prevCfgModel string) {
	if m.existingCfg == nil {
		return
	}
	if m.isCustomProvider {
		m.existingCfg.CustomProviders[m.providerName] = prevEntry
		m.syncModelsFromConfig()
	} else {
		m.existingCfg.Providers[m.providerName] = prevEntry
	}
	rollbackCfgActiveModel(m.existingCfg, m.providerName, prevCfgModel)
}

func (m providerTUIModel) isUserAddedOfficialModel(name string) bool {
	if m.activeTab != tabOfficial {
		return false
	}
	provider := m.currentProvider()
	key, err := m.officialProviderKey()
	return err == nil && isUserAddedOfficialModelName(name, key, registryModelsForProvider(provider.Name, provider.Models), m.existingCfg)
}

// cursorOnDeletableModel reports whether the model-step cursor is on a row that
// can be deleted (not on "Enter custom model name...").
func (m providerTUIModel) cursorOnDeletableModel() bool {
	if m.step != stepModel || m.confirmingDeleteModel {
		return false
	}
	models := m.models()
	if m.modelIdx >= len(models) {
		return false
	}
	switch m.activeTab {
	case tabCustom:
		return m.customIdx < len(m.customProviders)
	case tabOfficial:
		return m.isUserAddedOfficialModel(models[m.modelIdx])
	default:
		return false
	}
}

func (m providerTUIModel) models() []string {
	switch m.activeTab {
	case tabOfficial:
		provider := m.currentProvider()
		models := registryModelsForProvider(provider.Name, provider.Models)
		if key, err := m.officialProviderKey(); err == nil && m.existingCfg != nil {
			if entry, ok := m.existingCfg.Providers[key]; ok {
				models = mergeModelLists(models, entry.Models)
			}
		}
		return models
	case tabCustom:
		if cp, ok := m.selectedCustomProvider(); ok {
			return cp.entry.Models
		}
	}
	return nil
}

func (m *providerTUIModel) prepareModelSelection(providerName, configModel string) {
	m.modelIdx = 0
	m.customModel = false
	m.modelInput.Blur()
	m.modelInput.SetValue("")

	currentModel := configModel
	if providerName != "" && m.sessionModelPick != nil {
		if pick, ok := m.sessionModelPick[providerName]; ok && pick != "" {
			currentModel = pick
		}
	}

	models := m.models()
	if currentModel == "" {
		return
	}

	for i, model := range models {
		if model == currentModel {
			m.modelIdx = i
			return
		}
	}
	m.modelIdx = len(models)
	m.modelInput.SetValue(currentModel)
}

func (m providerTUIModel) providerNameForModelStep() string {
	switch m.activeTab {
	case tabOfficial:
		key, _ := m.officialProviderKey()
		return key
	case tabCustom:
		if cp, ok := m.selectedCustomProvider(); ok {
			return cp.name
		}
	}
	return ""
}

func (m *providerTUIModel) recordSessionModelPick(model string) {
	if model == "" {
		return
	}
	name := m.providerNameForModelStep()
	if name == "" {
		return
	}
	if m.sessionModelPick == nil {
		m.sessionModelPick = make(map[string]string)
	}
	m.sessionModelPick[name] = model
}

func (m *providerTUIModel) customProviderEntry(name string, fallback ProviderEntry) ProviderEntry {
	if m.existingCfg != nil {
		if entry, ok := m.existingCfg.CustomProviders[name]; ok {
			return entry
		}
	}
	return fallback
}

func (m *providerTUIModel) syncSessionModelSelection() error {
	if m.existingCfg == nil {
		return nil
	}
	model := m.selectedModelFromState()
	if model == "" {
		return nil
	}
	// Remember the pick for in-wizard navigation only; persist provider/model on
	// final confirm (applyOfficialProviderConfig / applyCustomProviderConfig).
	m.recordSessionModelPick(model)
	return nil
}

func (m providerTUIModel) isCustomModelItem(idx int) bool {
	return idx == len(m.models())
}

func (m providerTUIModel) modelCount() int {
	return len(m.models()) + 1
}

func (m providerTUIModel) customListCount() int {
	return len(m.customProviders) + 1
}

// --- Update ---

func (m providerTUIModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyPressMsg:
		key := msg.String()

		if m.step == stepModel && m.customModel {
			return m.updateCustomModelInput(key, msg)
		}

		if m.step == stepAPIKey {
			return m.updateAPIKeyInput(key, msg)
		}

		if m.step == stepProvider && (m.creatingCustom || m.editingCustom) {
			return m.updateCustomProviderForm(key, msg)
		}

		if m.step == stepProvider && m.inManualForm {
			return m.updateManualForm(key, msg)
		}

		if m.step == stepProvider && m.confirmingDelete {
			return m.updateDeleteConfirm(key)
		}

		if m.step == stepModel && m.confirmingDeleteModel {
			return m.updateDeleteModelConfirm(key)
		}

		switch key {
		case "ctrl+c":
			m.cancelled = true
			return m, tea.Quit

		case "esc":
			if m.step == stepProvider {
				m.cancelled = true
				return m, tea.Quit
			}
			m.step--
			m.formError = ""
			return m, nil

		case "enter":
			return m.handleEnter()

		case "up", "k":
			return m.handleUp()

		case "down", "j":
			return m.handleDown()

		case "left", "h":
			if m.step == stepProvider {
				if m.activeTab > 0 {
					m.activeTab--
					m.formError = ""
				}
			}
			return m, nil

		case "right", "l":
			if m.step == stepProvider {
				if m.activeTab < tabCount-1 {
					m.activeTab++
					m.formError = ""
				}
			}
			return m, nil

		case "tab":
			if m.step == stepProvider {
				m.activeTab = (m.activeTab + 1) % tabCount
				m.formError = ""
			}
			return m, nil

		case "d":
			if m.step == stepProvider && m.activeTab == tabCustom && !m.creatingCustom && m.customIdx < len(m.customProviders) {
				m.confirmingDelete = true
				m.deleteTargetIdx = m.customIdx
				m.deleteTargetName = m.customProviders[m.customIdx].name
				return m, nil
			}
			if m.step == stepModel && m.cursorOnDeletableModel() {
				models := m.models()
				m.confirmingDeleteModel = true
				m.deleteModelName = models[m.modelIdx]
				return m, nil
			}
			return m, nil

		case "e":
			if m.step == stepProvider && m.activeTab == tabCustom && !m.creatingCustom && m.customIdx < len(m.customProviders) {
				m.enterEditCustomProvider()
				return m, m.cpNameInput.Focus()
			}
			return m, nil
		}

	default:
		if m.step == stepProvider && (m.creatingCustom || m.editingCustom) {
			return m.passThroughCPInput(msg)
		}
		if m.step == stepProvider && m.inManualForm {
			return m.passThroughManualInput(msg)
		}
		if m.step == stepAPIKey {
			if m.apiKeyMasked && isUserEditMsg(msg) {
				m.beginAPIKeyReplace()
			}
			var cmd tea.Cmd
			m.apiKeyInput, cmd = m.apiKeyInput.Update(msg)
			return m, cmd
		}
		if m.step == stepModel && m.customModel {
			var cmd tea.Cmd
			m.modelInput, cmd = m.modelInput.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m providerTUIModel) updateCustomModelInput(key string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.customModel = false
		m.modelInput.Blur()
		m.modelInput.SetValue("")
		m.formError = ""
		return m, nil
	case "enter":
		name := strings.TrimSpace(m.modelInput.Value())
		if name == "" {
			return m, nil
		}
		if llm.ModelListContains(m.models(), name) {
			m.formError = fmt.Sprintf("Already in list: %s", name)
			return m, nil
		}
		m.formError = ""
		persisted, err := m.persistCustomModelName(name)
		if err != nil {
			m.formError = err.Error()
			return m, nil
		}
		if !persisted {
			// No active provider context — refuse with an error message.
			m.formError = "no active provider to attach this model to"
			return m, nil
		}
		m.customModel = false
		m.modelInput.Blur()
		m.modelInput.SetValue("")
		// Reposition the cursor on the first newly-added model so the user
		// can see what just landed.
		m.refreshModelSelectionForCustom()
		return m, nil
	default:
		var cmd tea.Cmd
		m.modelInput, cmd = m.modelInput.Update(msg)
		m.formError = ""
		return m, cmd
	}
}

// persistCustomModelName appends a single model name to the active provider's
// Models list (official or custom) and saves the config. It does not change
// the active model — the user picks that explicitly from the list afterwards.
//
// Returns (persisted, error). When no provider is active (neither official
// nor custom), persisted is false and the caller decides how to handle it.
func (m *providerTUIModel) persistCustomModelName(name string) (bool, error) {
	if name == "" {
		return false, fmt.Errorf("model name must not be empty")
	}
	if m.existingCfg == nil {
		return false, nil
	}
	switch m.activeTab {
	case tabCustom:
		cp, ok := m.selectedCustomProvider()
		if !ok {
			return false, nil
		}
		entry := m.customProviderEntry(cp.name, cp.entry)
		prevEntry := cloneProviderEntry(entry)
		entry.Models = append(entry.Models, name)
		if m.existingCfg.CustomProviders == nil {
			m.existingCfg.CustomProviders = make(map[string]ProviderEntry)
		}
		m.existingCfg.CustomProviders[cp.name] = entry
		cp.entry = entry
		m.customProviders[m.customIdx] = cp
		if m.configPath != "" {
			if err := saveConfig(m.configPath, m.existingCfg); err != nil {
				if !m.reloadConfigAfterSaveFailure() {
					m.existingCfg.CustomProviders[cp.name] = prevEntry
					cp.entry = prevEntry
					m.customProviders[m.customIdx] = cp
				}
				return false, fmt.Errorf("failed to save models: %w", err)
			}
		}
		m.savedInSession = true
		return true, nil
	case tabOfficial:
		key, err := m.officialProviderKey()
		if err != nil || key == "" {
			return false, err
		}
		if m.existingCfg.Providers == nil {
			m.existingCfg.Providers = make(map[string]ProviderEntry)
		}
		entry := m.existingCfg.Providers[key]
		prevEntry := cloneProviderEntry(entry)
		entry.Models = append(entry.Models, name)
		m.existingCfg.Providers[key] = entry
		// Intentionally do not mutate m.providers[officialIdx].Models: that slice
		// is a read-only snapshot from the provider registry (llm.ListProviders).
		// User-added models live only in existingCfg.Providers; models() merges both
		// at display time, unlike custom tab where customProviders is the sole list.
		if m.configPath != "" {
			if err := saveConfig(m.configPath, m.existingCfg); err != nil {
				if !m.reloadConfigAfterSaveFailure() {
					m.existingCfg.Providers[key] = prevEntry
				}
				return false, fmt.Errorf("failed to save models: %w", err)
			}
		}
		m.savedInSession = true
		return true, nil
	default:
		return false, fmt.Errorf("unsupported tab for custom model: %v", m.activeTab)
	}
}

const maskedSecretDisplayLen = 20

func maskedSecretPlaceholder() string {
	return strings.Repeat("*", maskedSecretDisplayLen)
}

// isUserEditMsg reports whether msg represents user text input (typing or paste).
func isUserEditMsg(msg tea.Msg) bool {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
		return true
	default:
		return false
	}
}

// beginAPIKeyReplace switches from the fixed-length mask placeholder to edit
// mode so the next keystroke or paste fully replaces the saved key. While
// editing, EchoPassword shows one '*' per typed character.
func (m *providerTUIModel) beginAPIKeyReplace() {
	if !m.apiKeyMasked {
		return
	}
	m.apiKeyMasked = false
	m.apiKeyOriginal = ""
	m.apiKeyInput.SetValue("")
}

// customAPIKeyForSave reports the API key to persist and whether the user edited
// the field (vs left the masked placeholder untouched).
func (m providerTUIModel) customAPIKeyForSave() (key string, edited bool) {
	if m.apiKeyMasked {
		return m.apiKeyOriginal, false
	}
	return strings.TrimSpace(m.apiKeyInput.Value()), true
}

// beginManualTokenReplace is the manual-tab equivalent of beginAPIKeyReplace.
func (m *providerTUIModel) beginManualTokenReplace() {
	if !m.manualTokenMasked {
		return
	}
	m.manualTokenMasked = false
	m.manualTokenOriginal = ""
	m.manualTokenInput.SetValue("")
}

// refreshModelSelectionForCustom moves the cursor to "Enter custom model name..."
// after the user adds models via the input field.
func (m *providerTUIModel) refreshModelSelectionForCustom() {
	models := m.models()
	m.modelIdx = 0
	if len(models) == 0 {
		return
	}
	m.modelIdx = len(models) // land on "Enter custom model name..."
}

func officialProviderEnvKeySet(p llm.Provider) bool {
	return p.EnvVar != "" && os.Getenv(p.EnvVar) != ""
}

// officialAPIKeyRequiredError mirrors the wording applyOfficialProviderConfig
// uses for the same failure, so the interactive and non-interactive paths name
// the same options in the same order (static key -> api_key_cmd -> env var).
func officialAPIKeyRequiredError(p llm.Provider) string {
	// Each alternative is independently gated: a provider with no Name still gets
	// the env-var hint, and vice versa. Naming api_key_cmd here is the point --
	// the step used to reject a provider that resolves fine through a command.
	var alternatives []string
	if p.Name != "" {
		alternatives = append(alternatives, fmt.Sprintf("set providers.%s.api_key_cmd", p.Name))
	}
	if p.EnvVar != "" {
		alternatives = append(alternatives, fmt.Sprintf("set $%s", p.EnvVar))
	}
	if len(alternatives) == 0 {
		return "API key is required"
	}
	return fmt.Sprintf("API key is required (configure it, %s)", strings.Join(alternatives, ", or "))
}

// apiKeyCmdForStep returns the api_key_cmd already configured for the provider
// the API-key step is editing, reading the same config entry loadExistingAPIKey
// reads the static key from. The step serves the Official and Custom tabs; the
// Manual tab has its own form and uses llm.auth_token_cmd instead.
//
// Trimmed because the resolver treats a whitespace-only command as unset (see
// tryOCRConfig). Returning it verbatim would let this step accept an empty API
// key on the strength of an `api_key_cmd` of "   ", saving a config the resolver
// then rejects with "no api_key or api_key_cmd configured".
func (m providerTUIModel) apiKeyCmdForStep() string {
	switch m.activeTab {
	case tabOfficial:
		if m.existingCfg == nil {
			return ""
		}
		return strings.TrimSpace(m.existingCfg.Providers[m.providerNameForModelStep()].APIKeyCmd)
	case tabCustom:
		if cp, ok := m.selectedCustomProvider(); ok {
			return strings.TrimSpace(m.customProviderEntry(cp.name, cp.entry).APIKeyCmd)
		}
	}
	return ""
}

func (m providerTUIModel) officialProviderUsesExternalCredentials() bool {
	p := m.currentProvider()
	var entry ProviderEntry
	if m.existingCfg != nil {
		entry = m.existingCfg.Providers[m.providerNameForModelStep()]
	}
	return providerUsesExternalCredentials(p, entry)
}

func (m providerTUIModel) apiKeyStepCanConfirm() (ok bool, errMsg string) {
	if m.apiKeyOriginal != "" {
		return true, ""
	}
	if !m.apiKeyMasked && strings.TrimSpace(m.apiKeyInput.Value()) != "" {
		return true, ""
	}
	// Resolver precedence is static key -> api_key_cmd -> env var, so an already
	// configured command satisfies the requirement: the field renders blank for
	// such a provider and must still be confirmable.
	if m.apiKeyCmdForStep() != "" {
		return true, ""
	}
	if m.activeTab == tabOfficial {
		p := m.currentProvider()
		if m.officialProviderUsesExternalCredentials() {
			// Reachable when an existing config is edited: an empty key is the
			// correct state when credentials are supplied outside the config.
			return true, ""
		}
		if officialProviderEnvKeySet(p) {
			return true, ""
		}
		return false, officialAPIKeyRequiredError(llm.Provider{Name: m.providerNameForModelStep(), EnvVar: p.EnvVar})
	}
	if cp, ok := m.selectedCustomProvider(); ok && cp.name != "" {
		return false, fmt.Sprintf("API key is required (configure it or set custom_providers.%s.api_key_cmd)", cp.name)
	}
	return false, "API key is required"
}

func (m providerTUIModel) updateAPIKeyInput(key string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.apiKeyInput.Blur()
		m.step = stepModel
		m.formError = ""
		return m, nil
	case "enter":
		if ok, errMsg := m.apiKeyStepCanConfirm(); !ok {
			m.formError = errMsg
			return m, nil
		}
		m.formError = ""
		m.confirmed = true
		return m, tea.Quit
	case "ctrl+c":
		m.cancelled = true
		return m, tea.Quit
	default:
		if m.apiKeyMasked {
			m.beginAPIKeyReplace()
		}
		var cmd tea.Cmd
		m.apiKeyInput, cmd = m.apiKeyInput.Update(msg)
		m.formError = ""
		return m, cmd
	}
}

func (m providerTUIModel) updateCustomProviderForm(key string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c":
		m.cancelled = true
		return m, tea.Quit
	case "esc":
		if m.cpStep == cpStepName {
			m.creatingCustom = false
			m.editingCustom = false
			m.editTargetName = ""
			m.cpNameInput.Blur()
			m.cpNameInput.SetValue("")
			m.cpURLInput.SetValue("")
			m.cpAuthInput.SetValue("")
			m.apiKeyInput.SetValue("")
			m.apiKeyMasked = false
			m.apiKeyOriginal = ""
			m.formError = ""
			return m, nil
		}
		m.blurCPStep()
		if m.editingCustom && m.cpStep == cpStepAPIKey {
			m.cpStep = cpStepBaseURL
		} else {
			m.cpStep--
		}
		m.formError = ""
		return m, m.focusCPStep()
	case "enter":
		return m.handleCustomFormEnter()
	default:
		if m.cpStep == cpStepProtocol {
			switch key {
			case "up", "k":
				if m.cpProtocolIdx > 0 {
					m.cpProtocolIdx--
				}
				return m, nil
			case "down", "j":
				if m.cpProtocolIdx < len(cpProtocols)-1 {
					m.cpProtocolIdx++
				}
				return m, nil
			}
		}
		if m.cpStep == cpStepAPIKey {
			if m.apiKeyMasked {
				m.beginAPIKeyReplace()
			}
			var cmd tea.Cmd
			m.apiKeyInput, cmd = m.apiKeyInput.Update(msg)
			return m, cmd
		}
		return m.passThroughCPInput(msg)
	}
}

func (m *providerTUIModel) enterEditCustomProvider() {
	cp := m.customProviders[m.customIdx]
	entry := m.customProviderEntry(cp.name, cp.entry)
	m.editingCustom = true
	m.editTargetName = cp.name
	m.cpStep = cpStepName
	m.formError = ""
	m.cpProtocolIdx = cpProtocolIndex(entry.Protocol)
	m.cpNameInput.SetValue(cp.name)
	m.cpURLInput.SetValue(entry.URL)
	m.cpAuthInput.SetValue(entry.AuthHeader)
	if entry.APIKey != "" {
		m.apiKeyOriginal = entry.APIKey
		m.apiKeyMasked = true
		m.apiKeyInput.SetValue(maskedSecretPlaceholder())
	} else {
		m.apiKeyInput.SetValue("")
		m.apiKeyMasked = false
		m.apiKeyOriginal = ""
	}
}

func authHeaderFormError(raw string) string {
	return fmt.Sprintf(
		"Unsupported Auth Header %q. Use 'authorization' (default), 'x-api-key', or leave empty.",
		strings.TrimSpace(raw),
	)
}

const manualAuthTokenRequiredError = "Auth token is required (configure it or set llm.auth_token_cmd; whitespace-only input is not accepted)"

const manualURLRequiredError = "URL is required (for example https://api.example.com/v1)"

// manualURLFormError words a rejected Base URL so the manual form can keep the
// cursor on the URL field; applyManualConfig still validates at save time.
func manualURLFormError(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return manualURLRequiredError
	}
	if err := validateBaseURL(trimmed); err != nil {
		return fmt.Sprintf("Invalid URL: %v", err)
	}
	return ""
}

// manualAuthTokenCmd returns the configured llm.auth_token_cmd, which the
// resolver runs when llm.auth_token is empty. Trimmed for the same reason as
// apiKeyCmdForStep: the resolver treats a whitespace-only command as unset.
func (m providerTUIModel) manualAuthTokenCmd() string {
	if m.existingCfg == nil {
		return ""
	}
	return strings.TrimSpace(m.existingCfg.Llm.AuthTokenCmd)
}

func (m providerTUIModel) handleCustomFormEnter() (tea.Model, tea.Cmd) {
	switch m.cpStep {
	case cpStepName:
		if err := m.validateCustomProviderName(m.cpNameInput.Value()); err != nil {
			m.formError = err.Error()
			return m, m.cpNameInput.Focus()
		}
		m.formError = ""
		m.cpNameInput.Blur()
		m.cpStep = cpStepProtocol
		return m, nil
	case cpStepProtocol:
		if m.cpAmbientProtocol() {
			return m.finishCustomForm()
		}
		m.cpStep = cpStepBaseURL
		return m, m.cpURLInput.Focus()
	case cpStepBaseURL:
		if m.cpURLInput.Value() == "" {
			return m, nil
		}
		m.cpURLInput.Blur()
		m.cpStep = cpStepAPIKey
		if m.creatingCustom {
			m.apiKeyInput.SetValue("")
			m.apiKeyMasked = false
		}
		return m, m.focusCPStep()
	case cpStepAPIKey:
		m.apiKeyInput.Blur()
		m.cpStep = cpStepAuthHeader
		return m, m.cpAuthInput.Focus()
	case cpStepAuthHeader:
		raw := m.cpAuthInput.Value()
		if _, err := llm.NormalizeAuthHeader(raw); err != nil {
			m.formError = authHeaderFormError(raw)
			return m, nil
		}
		m.cpAuthInput.Blur()
		return m.finishCustomForm()
	}
	return m, nil
}

// finishCustomForm saves the Custom provider form. It runs from the auth-header
// step for a token-based protocol and from the protocol step for an ambient one,
// which has nothing further to collect.
func (m providerTUIModel) finishCustomForm() (tea.Model, tea.Cmd) {
	if m.editingCustom {
		r := m.result()
		if err := m.applyEditCustomProviderSave(); err != nil {
			return m, m.focusCPStep()
		}
		// Edit succeeded — drop the user into the model list for this provider.
		m.editingCustom = false
		m.editTargetName = ""
		m.apiKeyInput.SetValue("")
		m.apiKeyMasked = false
		m.apiKeyOriginal = ""
		if idx := m.findCustomIdx(r.provider); idx >= 0 {
			m.customIdx = idx
		}
		m.step = stepModel
		entry := m.customProviderEntry(r.provider, ProviderEntry{})
		m.prepareModelSelection(r.provider, activeModelForProvider(m.existingCfg, r.provider, entry))
		return m, nil
	}
	if m.creatingCustom {
		return m.applyCreateCustomProvider()
	}
	m.confirmed = true
	return m, tea.Quit
}

func (m providerTUIModel) applyCreateCustomProvider() (tea.Model, tea.Cmd) {
	if m.existingCfg == nil {
		m.formError = "failed to save: config not loaded"
		return m, nil
	}
	if m.configPath == "" {
		m.formError = "failed to save: config path not available"
		return m, nil
	}
	r := m.result()
	if err := m.validateCustomProviderName(r.provider); err != nil {
		m.formError = err.Error()
		m.blurCPStep()
		m.cpStep = cpStepName
		return m, m.cpNameInput.Focus()
	}

	backupProviders := cloneCustomProvidersMap(m.existingCfg.CustomProviders)
	if m.existingCfg.CustomProviders == nil {
		m.existingCfg.CustomProviders = make(map[string]ProviderEntry)
	}

	entry := ProviderEntry{
		URL:        r.url,
		Protocol:   r.protocol,
		AuthHeader: r.authHeader,
		APIKey:     strings.TrimSpace(m.apiKeyInput.Value()),
	}
	if r.protocol == llm.ProtocolAnthropicBedrock {
		entry.APIKey = ""
	}
	m.existingCfg.CustomProviders[r.provider] = entry

	if err := saveConfig(m.configPath, m.existingCfg); err != nil {
		m.existingCfg.CustomProviders = backupProviders
		m.formError = fmt.Sprintf("failed to save: %v", err)
		return m, m.focusCPStep()
	}

	m.customProviders = collectCustomProviders(m.existingCfg)
	if idx := m.findCustomIdx(r.provider); idx >= 0 {
		m.customIdx = idx
	}
	m.creatingCustom = false
	m.cpNameInput.SetValue("")
	m.cpURLInput.SetValue("")
	m.cpAuthInput.SetValue("")
	m.apiKeyInput.SetValue("")
	m.apiKeyMasked = false
	m.apiKeyOriginal = ""
	m.formError = ""
	m.cpStep = cpStepName
	m.savedInSession = true
	// Drop into the model selection step so the user picks/adds a model for
	// the newly created provider right away.
	m.step = stepModel
	m.prepareModelSelection(r.provider, "")
	return m, nil
}

// cloneProviderEntry deep-copies a ProviderEntry so callers (rollback paths,
// map cloning) can safely mutate the returned value without aliasing the
// original's slice or map fields.
func cloneProviderEntry(v ProviderEntry) ProviderEntry {
	out := ProviderEntry{
		APIKey:     v.APIKey,
		APIKeyCmd:  v.APIKeyCmd,
		URL:        v.URL,
		Protocol:   v.Protocol,
		Model:      v.Model,
		Models:     append([]string(nil), v.Models...),
		AuthHeader: v.AuthHeader,
		TimeoutSec: v.TimeoutSec,
		RetryCodes: append([]int(nil), v.RetryCodes...),
		AWSProfile: v.AWSProfile,
		AWSRegion:  v.AWSRegion,
	}
	if v.MaxRetries != nil {
		out.MaxRetries = new(*v.MaxRetries)
	}
	out.unknownJSONFields = cloneUnknownJSONFields(v.unknownJSONFields)
	if v.ExtraBody != nil {
		out.ExtraBody = make(map[string]any, len(v.ExtraBody))
		maps.Copy(out.ExtraBody, v.ExtraBody)
	}
	if v.ExtraHeaders != nil {
		out.ExtraHeaders = make(map[string]string, len(v.ExtraHeaders))
		maps.Copy(out.ExtraHeaders, v.ExtraHeaders)
	}
	return out
}

func cloneUnknownJSONFields(src map[string]json.RawMessage) map[string]json.RawMessage {
	if src == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(src))
	for key, value := range src {
		out[key] = append(json.RawMessage(nil), value...)
	}
	return out
}

func cloneCustomProvidersMap(src map[string]ProviderEntry) map[string]ProviderEntry {
	if src == nil {
		return nil
	}
	out := make(map[string]ProviderEntry, len(src))
	for k, v := range src {
		out[k] = cloneProviderEntry(v)
	}
	return out
}

func cloneCustomProviderList(src []customProviderListItem) []customProviderListItem {
	out := make([]customProviderListItem, len(src))
	for i, cp := range src {
		out[i] = customProviderListItem{name: cp.name, entry: cloneProviderEntry(cp.entry)}
	}
	return out
}

func (m *providerTUIModel) applyEditCustomProviderSave() error {
	if m.existingCfg == nil {
		m.formError = "failed to save: config not loaded"
		return fmt.Errorf("config not loaded")
	}
	if m.configPath == "" {
		m.formError = "failed to save: config path not available"
		return fmt.Errorf("config path not available")
	}
	r := m.result()
	if err := m.validateCustomProviderName(r.provider); err != nil {
		m.formError = err.Error()
		m.blurCPStep()
		m.cpStep = cpStepName
		return err
	}
	backupProviders := cloneCustomProvidersMap(m.existingCfg.CustomProviders)
	backupActiveProvider := m.existingCfg.Provider
	backupActiveModel := m.existingCfg.Model
	backupCustomList := cloneCustomProviderList(m.customProviders)

	if m.existingCfg.CustomProviders == nil {
		m.existingCfg.CustomProviders = make(map[string]ProviderEntry)
	}
	entry := m.existingCfg.CustomProviders[r.editTargetName]
	if r.model != "" {
		entry.Model = r.model
	}
	if len(r.models) > 0 {
		entry.Models = append([]string(nil), r.models...)
	}
	entry.Models = ensureModelInList(entry.Models, r.model)
	// Optional fields are always applied so users can intentionally clear them.
	// To detect "user cleared the API key" vs "user left it masked/untouched",
	// apiKey is only overwritten when the user actively typed something.
	entry.URL = r.url
	entry.Protocol = r.protocol
	entry.AuthHeader = r.authHeader
	if key, edited := m.customAPIKeyForSave(); edited {
		entry.APIKey = key
	}
	// Switching an entry to an ambient protocol drops the key it no longer uses,
	// rather than leaving a live credential in a file nothing reads it from.
	if entry.Protocol == llm.ProtocolAnthropicBedrock {
		entry.APIKey = ""
	}
	// If name changed, delete old key
	if r.editTargetName != "" && r.editTargetName != r.provider {
		if m.existingCfg.isActiveCustomProvider(r.editTargetName) {
			m.existingCfg.Provider = r.provider
		}
		delete(m.existingCfg.CustomProviders, r.editTargetName)
	}
	m.existingCfg.CustomProviders[r.provider] = entry

	if err := saveConfig(m.configPath, m.existingCfg); err != nil {
		m.formError = fmt.Sprintf("failed to save: %v", err)
		if reloaded, reloadErr := loadOrCreateConfig(m.configPath); reloadErr == nil {
			m.existingCfg = reloaded
			m.customProviders = collectCustomProviders(reloaded)
		} else {
			m.existingCfg.CustomProviders = backupProviders
			m.existingCfg.Provider = backupActiveProvider
			m.existingCfg.Model = backupActiveModel
			m.customProviders = backupCustomList
		}
		return fmt.Errorf("save config: %w", err)
	}
	m.customProviders = collectCustomProviders(m.existingCfg)
	if idx := m.findCustomIdx(r.provider); idx >= 0 {
		m.customIdx = idx
	}
	m.savedInSession = true
	return nil
}

func (m providerTUIModel) findCustomIdx(name string) int {
	for i, cp := range m.customProviders {
		if cp.name == name {
			return i
		}
	}
	return -1
}

func (m *providerTUIModel) blurCPStep() {
	switch m.cpStep {
	case cpStepName:
		m.cpNameInput.Blur()
	case cpStepBaseURL:
		m.cpURLInput.Blur()
	case cpStepAPIKey:
		m.apiKeyInput.Blur()
	case cpStepAuthHeader:
		m.cpAuthInput.Blur()
	}
}

func (m *providerTUIModel) focusCPStep() tea.Cmd {
	switch m.cpStep {
	case cpStepName:
		return m.cpNameInput.Focus()
	case cpStepBaseURL:
		return m.cpURLInput.Focus()
	case cpStepAPIKey:
		return m.apiKeyInput.Focus()
	case cpStepAuthHeader:
		return m.cpAuthInput.Focus()
	}
	return nil
}

func (m providerTUIModel) passThroughCPInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.cpStep {
	case cpStepName:
		m.cpNameInput, cmd = m.cpNameInput.Update(msg)
	case cpStepBaseURL:
		m.cpURLInput, cmd = m.cpURLInput.Update(msg)
	case cpStepAPIKey:
		if m.apiKeyMasked && isUserEditMsg(msg) {
			m.beginAPIKeyReplace()
		}
		m.apiKeyInput, cmd = m.apiKeyInput.Update(msg)
	case cpStepAuthHeader:
		m.cpAuthInput, cmd = m.cpAuthInput.Update(msg)
	}
	if _, ok := msg.(tea.KeyPressMsg); ok {
		m.formError = ""
	}
	return m, cmd
}

func (m providerTUIModel) updateManualForm(key string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c":
		m.cancelled = true
		return m, tea.Quit
	case "esc":
		if m.manualStep == manualStepURL {
			m.inManualForm = false
			m.manualURLInput.Blur()
			if m.existingCfg != nil {
				m.manualURLInput.SetValue(m.existingCfg.Llm.URL)
				m.manualModelInput.SetValue(m.existingCfg.Llm.Model)
				m.manualAuthHeaderInput.SetValue(m.existingCfg.Llm.AuthHeader)
				if m.existingCfg.Llm.AuthToken != "" {
					m.manualTokenOriginal = m.existingCfg.Llm.AuthToken
					m.manualTokenMasked = true
					m.manualTokenInput.SetValue(maskedSecretPlaceholder())
				} else {
					m.manualTokenInput.SetValue("")
					m.manualTokenMasked = false
					m.manualTokenOriginal = ""
				}
			} else {
				m.manualURLInput.SetValue("")
				m.manualModelInput.SetValue("")
				m.manualAuthHeaderInput.SetValue("")
				m.manualTokenInput.SetValue("")
				m.manualTokenMasked = false
				m.manualTokenOriginal = ""
			}
			m.formError = ""
			return m, nil
		}
		m.blurManualStep()
		m.manualStep--
		m.formError = ""
		return m, m.focusManualStep()
	case "enter":
		return m.handleManualFormEnter()
	default:
		if m.manualStep == manualStepProtocol {
			switch key {
			case "up", "k":
				if m.manualProtocolIdx > 0 {
					m.manualProtocolIdx--
				}
				return m, nil
			case "down", "j":
				if m.manualProtocolIdx < len(manualProtocols)-1 {
					m.manualProtocolIdx++
				}
				return m, nil
			}
		}
		if m.manualStep == manualStepAuthToken && m.manualTokenMasked {
			m.beginManualTokenReplace()
		}
		return m.passThroughManualInput(msg)
	}
}

func (m providerTUIModel) updateDeleteConfirm(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y", "Y":
		if m.deleteTargetIdx < 0 || m.deleteTargetIdx >= len(m.customProviders) {
			m.confirmingDelete = false
			return m, nil
		}
		if m.existingCfg != nil {
			if _, err := deleteCustomProvider(m.existingCfg, m.deleteTargetName); err != nil {
				m.formError = err.Error()
				m.confirmingDelete = false
				return m, nil
			}
		}
		m.deletedProviders = append(m.deletedProviders, m.deleteTargetName)
		newList := make([]customProviderListItem, 0, len(m.customProviders)-1)
		newList = append(newList, m.customProviders[:m.deleteTargetIdx]...)
		newList = append(newList, m.customProviders[m.deleteTargetIdx+1:]...)
		m.customProviders = newList
		if m.customIdx >= len(m.customProviders) && m.customIdx > 0 {
			m.customIdx = len(m.customProviders) - 1
		}
		if m.existingCfg != nil {
			if m.configPath != "" {
				if err := saveConfig(m.configPath, m.existingCfg); err != nil {
					if reloaded, reloadErr := loadOrCreateConfig(m.configPath); reloadErr == nil {
						m.existingCfg = reloaded
						m.customProviders = collectCustomProviders(reloaded)
					}
					m.formError = fmt.Sprintf("failed to save: %v", err)
					m.confirmingDelete = false
					return m, nil
				}
			}
		}
		m.savedInSession = true
		m.confirmingDelete = false
		return m, nil
	case "n", "N", "esc":
		m.confirmingDelete = false
		return m, nil
	case "ctrl+c":
		m.cancelled = true
		return m, tea.Quit
	}
	return m, nil
}

func (m providerTUIModel) updateDeleteModelConfirm(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y", "Y":
		switch m.activeTab {
		case tabCustom:
			return m.confirmDeleteCustomModel()
		case tabOfficial:
			return m.confirmDeleteOfficialModel()
		default:
			m.confirmingDeleteModel = false
		}
		return m, nil
	case "n", "N", "esc":
		m.confirmingDeleteModel = false
		return m, nil
	case "ctrl+c":
		m.cancelled = true
		return m, tea.Quit
	}
	return m, nil
}

func (m providerTUIModel) confirmDeleteCustomModel() (tea.Model, tea.Cmd) {
	if m.customIdx >= len(m.customProviders) {
		m.confirmingDeleteModel = false
		return m, nil
	}
	models := m.models()
	if m.modelIdx < len(models) {
		cp := m.customProviders[m.customIdx]
		prevEntry := cloneProviderEntry(cp.entry)
		prevCfgModel := ""
		if m.existingCfg != nil && m.existingCfg.isActiveProvider(cp.name) {
			prevCfgModel = m.existingCfg.Model
		}
		cp.entry = applyModelDeleteToEntry(cp.entry, m.deleteModelName)
		clearCfgActiveModelIfDeleted(m.existingCfg, cp.name, m.deleteModelName)
		m.customProviders[m.customIdx] = cp
		if m.existingCfg != nil {
			if m.existingCfg.CustomProviders == nil {
				m.existingCfg.CustomProviders = make(map[string]ProviderEntry)
			}
			m.existingCfg.CustomProviders[cp.name] = cp.entry
		}
		if m.configPath != "" {
			if err := saveConfig(m.configPath, m.existingCfg); err != nil {
				if !m.reloadConfigAfterSaveFailure() {
					cp.entry = prevEntry
					m.customProviders[m.customIdx] = cp
					if m.existingCfg != nil {
						m.existingCfg.CustomProviders[cp.name] = prevEntry
						rollbackCfgActiveModel(m.existingCfg, cp.name, prevCfgModel)
					}
				}
				m.formError = fmt.Sprintf("failed to save: %v", err)
				m.adjustModelIdxAfterDelete()
				m.confirmingDeleteModel = false
				return m, nil
			}
		}
		m.adjustModelIdxAfterDelete()
		m.savedInSession = true
	}
	m.confirmingDeleteModel = false
	return m, nil
}

func (m providerTUIModel) confirmDeleteOfficialModel() (tea.Model, tea.Cmd) {
	if !m.isUserAddedOfficialModel(m.deleteModelName) {
		m.confirmingDeleteModel = false
		return m, nil
	}
	key, err := m.officialProviderKey()
	if m.existingCfg == nil || err != nil || key == "" {
		m.confirmingDeleteModel = false
		return m, nil
	}
	if m.existingCfg.Providers == nil {
		m.existingCfg.Providers = make(map[string]ProviderEntry)
	}
	prevEntry := cloneProviderEntry(m.existingCfg.Providers[key])
	prevCfgModel := ""
	if m.existingCfg.isActiveProvider(key) {
		prevCfgModel = m.existingCfg.Model
	}
	entry := applyModelDeleteToEntry(m.existingCfg.Providers[key], m.deleteModelName)
	clearCfgActiveModelIfDeleted(m.existingCfg, key, m.deleteModelName)
	m.existingCfg.Providers[key] = entry
	if m.configPath != "" {
		if err := saveConfig(m.configPath, m.existingCfg); err != nil {
			if !m.reloadConfigAfterSaveFailure() {
				m.existingCfg.Providers[key] = prevEntry
				rollbackCfgActiveModel(m.existingCfg, key, prevCfgModel)
			}
			m.formError = fmt.Sprintf("failed to save: %v", err)
			m.adjustModelIdxAfterDelete()
			m.confirmingDeleteModel = false
			return m, nil
		}
	}
	m.adjustModelIdxAfterDelete()
	// In-memory delete succeeded; configPath may be empty in tests (no disk write).
	m.savedInSession = true
	m.confirmingDeleteModel = false
	return m, nil
}

func (m *providerTUIModel) adjustModelIdxAfterDelete() {
	updated := m.models()
	if m.modelIdx >= len(updated) {
		if len(updated) > 0 {
			m.modelIdx = len(updated) - 1
		} else {
			m.modelIdx = 0
		}
	}
}

// reloadConfigAfterSaveFailure reloads on-disk config and refreshes derived
// provider TUI state so the UI matches persisted data after a failed save.
// Returns false when reload could not run (e.g. missing/invalid config path).
func (m *providerTUIModel) reloadConfigAfterSaveFailure() bool {
	if m.configPath == "" {
		return false
	}
	reloaded, err := loadOrCreateConfig(m.configPath)
	if err != nil {
		return false
	}
	m.existingCfg = reloaded
	m.customProviders = collectCustomProviders(reloaded)
	return true
}

func (m providerTUIModel) handleManualFormEnter() (tea.Model, tea.Cmd) {
	switch m.manualStep {
	case manualStepURL:
		// Reject a bad URL here so a typo is fixed in place instead of after the
		// model and credentials have been typed in.
		if msg := manualURLFormError(m.manualURLInput.Value()); msg != "" {
			m.formError = msg
			return m, nil
		}
		m.formError = ""
		m.manualURLInput.SetValue(strings.TrimSpace(m.manualURLInput.Value()))
		m.manualURLInput.Blur()
		m.manualStep = manualStepProtocol
		return m, nil
	case manualStepProtocol:
		m.manualStep = manualStepModel
		return m, m.manualModelInput.Focus()
	case manualStepModel:
		if m.manualModelInput.Value() == "" {
			return m, nil
		}
		m.manualModelInput.Blur()
		m.manualStep = manualStepAuthToken
		return m, m.manualTokenInput.Focus()
	case manualStepAuthToken:
		// Same precedence as the provider tabs: an already configured
		// llm.auth_token_cmd stands in for a typed or saved token.
		if strings.TrimSpace(m.manualTokenInput.Value()) == "" && m.manualTokenOriginal == "" && m.manualAuthTokenCmd() == "" {
			m.formError = manualAuthTokenRequiredError
			return m, nil
		}
		m.formError = ""
		m.manualTokenInput.Blur()
		m.manualStep = manualStepAuthHeader
		return m, m.manualAuthHeaderInput.Focus()
	case manualStepAuthHeader:
		raw := m.manualAuthHeaderInput.Value()
		if _, err := llm.NormalizeAuthHeader(raw); err != nil {
			m.formError = authHeaderFormError(raw)
			return m, nil
		}
		m.manualAuthHeaderInput.Blur()
		m.confirmed = true
		return m, tea.Quit
	}
	return m, nil
}

func (m *providerTUIModel) blurManualStep() {
	switch m.manualStep {
	case manualStepURL:
		m.manualURLInput.Blur()
	case manualStepProtocol:
		// no input to blur
	case manualStepModel:
		m.manualModelInput.Blur()
	case manualStepAuthToken:
		m.manualTokenInput.Blur()
	case manualStepAuthHeader:
		m.manualAuthHeaderInput.Blur()
	}
}

func (m *providerTUIModel) focusManualStep() tea.Cmd {
	switch m.manualStep {
	case manualStepURL:
		return m.manualURLInput.Focus()
	case manualStepProtocol:
		return nil
	case manualStepModel:
		return m.manualModelInput.Focus()
	case manualStepAuthToken:
		return m.manualTokenInput.Focus()
	case manualStepAuthHeader:
		return m.manualAuthHeaderInput.Focus()
	}
	return nil
}

func (m providerTUIModel) passThroughManualInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.manualStep {
	case manualStepURL:
		m.manualURLInput, cmd = m.manualURLInput.Update(msg)
	case manualStepProtocol:
		return m, nil
	case manualStepModel:
		m.manualModelInput, cmd = m.manualModelInput.Update(msg)
	case manualStepAuthToken:
		if m.manualTokenMasked && isUserEditMsg(msg) {
			m.beginManualTokenReplace()
		}
		m.manualTokenInput, cmd = m.manualTokenInput.Update(msg)
	case manualStepAuthHeader:
		m.manualAuthHeaderInput, cmd = m.manualAuthHeaderInput.Update(msg)
	}
	if _, ok := msg.(tea.KeyPressMsg); ok {
		m.formError = ""
	}
	return m, cmd
}

func (m providerTUIModel) handleEnter() (tea.Model, tea.Cmd) {
	switch m.step {
	case stepProvider:
		switch m.activeTab {
		case tabOfficial:
			key, err := m.officialProviderKey()
			if err != nil {
				m.formError = err.Error()
				return m, nil
			}
			m.formError = ""
			m.step = stepModel
			currentModel := ""
			if m.existingCfg != nil {
				if entry, ok := m.existingCfg.Providers[key]; ok {
					currentModel = activeModelForProvider(m.existingCfg, key, entry)
				}
			}
			m.prepareModelSelection(key, currentModel)
			return m, nil

		case tabCustom:
			addIdx := len(m.customProviders)
			if m.customIdx == addIdx {
				m.creatingCustom = true
				m.cpStep = cpStepName
				m.cpProtocolIdx = 0 // default anthropic
				m.formError = ""
				m.cpNameInput.SetValue("")
				m.cpURLInput.SetValue("")
				m.cpAuthInput.SetValue("")
				m.apiKeyInput.SetValue("")
				m.apiKeyMasked = false
				return m, m.cpNameInput.Focus()
			}
			cp := m.customProviders[m.customIdx]
			if _, reserved := llm.LookupProvider(cp.name); reserved {
				m.formError = fmt.Sprintf("Provider name %q is reserved for a preset. Press e to rename this custom provider.", cp.name)
				return m, nil
			}
			m.step = stepModel
			entry := m.customProviderEntry(cp.name, cp.entry)
			m.prepareModelSelection(cp.name, activeModelForProvider(m.existingCfg, cp.name, entry))
			return m, nil

		case tabManual:
			m.inManualForm = true
			m.manualStep = manualStepURL
			return m, m.manualURLInput.Focus()
		}

	case stepModel:
		if m.isCustomModelItem(m.modelIdx) {
			m.customModel = true
			return m, m.modelInput.Focus()
		}
		if err := m.syncSessionModelSelection(); err != nil {
			m.formError = err.Error()
			return m, nil
		}
		if m.activeTab == tabOfficial && m.officialProviderUsesExternalCredentials() {
			// This provider has no key to collect, so the model step is the last
			// one. Showing an API-key prompt that must be left blank would read as
			// a step the user failed to complete.
			//
			// The api-key state still carries whatever the previously active
			// provider seeded (or the user typed before backing out), and
			// result() would report it as this provider's key — drop it.
			m.apiKeyOriginal = ""
			m.apiKeyMasked = false
			m.apiKeyInput.SetValue("")
			m.formError = ""
			m.confirmed = true
			return m, tea.Quit
		}
		m.step = stepAPIKey
		m.formError = ""
		m.loadExistingAPIKey()
		return m, m.apiKeyInput.Focus()
	}
	return m, nil
}

func (m providerTUIModel) handleUp() (tea.Model, tea.Cmd) {
	switch m.step {
	case stepProvider:
		m.formError = ""
		switch m.activeTab {
		case tabOfficial:
			if m.officialIdx > 0 {
				m.officialIdx--
			} else if len(m.providers) > 0 {
				m.officialIdx = len(m.providers) - 1
			}
		case tabCustom:
			if m.customIdx > 0 {
				m.customIdx--
			} else {
				m.customIdx = m.customListCount() - 1
			}
		}
	case stepModel:
		if m.modelIdx > 0 {
			m.modelIdx--
		} else {
			m.modelIdx = m.modelCount() - 1
		}
	}
	return m, nil
}

func (m providerTUIModel) handleDown() (tea.Model, tea.Cmd) {
	switch m.step {
	case stepProvider:
		m.formError = ""
		switch m.activeTab {
		case tabOfficial:
			if m.officialIdx < len(m.providers)-1 {
				m.officialIdx++
			} else if len(m.providers) > 0 {
				m.officialIdx = 0
			}
		case tabCustom:
			if m.customIdx < m.customListCount()-1 {
				m.customIdx++
			} else {
				m.customIdx = 0
			}
		}
	case stepModel:
		if m.modelIdx < m.modelCount()-1 {
			m.modelIdx++
		} else {
			m.modelIdx = 0
		}
	}
	return m, nil
}

func (m *providerTUIModel) loadExistingAPIKey() {
	m.apiKeyMasked = false
	m.apiKeyOriginal = ""
	m.apiKeyInput.SetValue("")
	if m.activeTab == tabCustom {
		if cp, ok := m.selectedCustomProvider(); ok && cp.entry.APIKey != "" {
			m.apiKeyOriginal = cp.entry.APIKey
			m.apiKeyMasked = true
			m.apiKeyInput.SetValue(maskedSecretPlaceholder())
		}
		return
	}
	if m.existingCfg == nil {
		return
	}
	if entry, ok := m.existingCfg.Providers[m.providerNameForModelStep()]; ok && entry.APIKey != "" {
		m.apiKeyOriginal = entry.APIKey
		m.apiKeyMasked = true
		m.apiKeyInput.SetValue(maskedSecretPlaceholder())
	}
}

func (m providerTUIModel) selectedModelFromState() string {
	if m.modelInput.Value() != "" && (m.customModel || m.isCustomModelItem(m.modelIdx)) {
		return m.modelInput.Value()
	}
	models := m.models()
	if m.modelIdx < len(models) {
		return models[m.modelIdx]
	}
	return ""
}

func (m providerTUIModel) result() providerTUIResult {
	switch m.activeTab {
	case tabOfficial:
		key := m.providerNameForModelStep()
		model := m.selectedModelFromState()
		if model == "" {
			model = m.sessionModelPickFor(key)
		}

		apiKey := ""
		if m.apiKeyMasked {
			apiKey = m.apiKeyOriginal
		} else {
			apiKey = strings.TrimSpace(m.apiKeyInput.Value())
		}

		return providerTUIResult{
			provider:         key,
			model:            model,
			apiKey:           apiKey,
			sessionModelPick: m.sessionModelPickSnapshot(),
		}

	case tabCustom:
		if m.creatingCustom || m.editingCustom {
			protocol := cpProtocols[m.cpProtocolIdx]
			apiKey := strings.TrimSpace(m.apiKeyInput.Value())
			if m.apiKeyMasked {
				apiKey = m.apiKeyOriginal
			}
			authHeader, _ := llm.NormalizeAuthHeader(m.cpAuthInput.Value())
			url := m.cpURLInput.Value()
			// An ambient protocol collects none of these. Clearing them also
			// covers switching an existing entry over to one: the url the
			// previous protocol needed is dead config under bedrock, and leaving
			// it behind is how a stale host outlives the change that removed it.
			if m.cpAmbientProtocol() {
				url, apiKey, authHeader = "", "", ""
			}
			r := providerTUIResult{
				provider:       m.cpNameInput.Value(),
				apiKey:         apiKey,
				isCustom:       true,
				isEdit:         m.editingCustom,
				editTargetName: m.editTargetName,
				url:            url,
				protocol:       protocol,
				authHeader:     authHeader,
			}
			// Models are managed in the model selection step, not in the
			// create/edit form. Preserve existing model/models when editing.
			if m.editingCustom {
				if idx := m.findCustomIdx(m.editTargetName); idx >= 0 {
					r.model = m.customProviders[idx].entry.Model
					r.models = m.customProviders[idx].entry.Models
				}
			}
			return r
		}
		if m.customIdx < len(m.customProviders) {
			cp := m.customProviders[m.customIdx]
			model := m.selectedModelFromState()
			if model == "" {
				model = m.sessionModelPickFor(cp.name)
			}
			if model == "" {
				model = cp.entry.Model
			}
			apiKey := ""
			if m.apiKeyMasked {
				apiKey = m.apiKeyOriginal
			} else {
				apiKey = strings.TrimSpace(m.apiKeyInput.Value())
			}
			return providerTUIResult{
				provider:         cp.name,
				model:            model,
				models:           append([]string(nil), cp.entry.Models...),
				apiKey:           apiKey,
				isCustom:         true,
				url:              cp.entry.URL,
				protocol:         cp.entry.Protocol,
				authHeader:       cp.entry.AuthHeader,
				sessionModelPick: m.sessionModelPickSnapshot(),
			}
		}
		return providerTUIResult{}

	case tabManual:
		// Trim like the Official and Custom tabs: a whitespace-only token must
		// never persist, or it wins precedence over a working auth_token_cmd
		// and sends "Authorization: Bearer  ".
		apiKey := strings.TrimSpace(m.manualTokenInput.Value())
		if m.manualTokenMasked || (apiKey == "" && m.manualTokenOriginal != "") {
			apiKey = m.manualTokenOriginal
		}
		authHeader, _ := llm.NormalizeAuthHeader(m.manualAuthHeaderInput.Value())
		return providerTUIResult{
			isManual:   true,
			url:        m.manualURLInput.Value(),
			model:      m.manualModelInput.Value(),
			apiKey:     apiKey,
			protocol:   manualProtocols[m.manualProtocolIdx],
			authHeader: authHeader,
		}
	}

	return providerTUIResult{}
}

func listCursorPrefix(isCursor bool) string {
	if isCursor {
		return "  " + tuiCursorStyle.Render(tuiCursor) + " "
	}
	return "    "
}

func listCursorPrefixForModel(isCursor, userAdded bool) string {
	if !isCursor {
		return "    "
	}
	if userAdded {
		return "  " + tuiUserModelCursorStyle.Render(tuiCursor) + " "
	}
	return listCursorPrefix(true)
}

func renderListName(name string, isCursor bool) string {
	if isCursor {
		return tuiSelectedItemStyle.Render(name)
	}
	return tuiItemStyle.Render(name)
}

func renderModelName(name string, isCursor, userAdded bool) string {
	if isCursor && userAdded {
		return tuiUserModelSelectedStyle.Render(name)
	}
	return renderListName(name, isCursor)
}

// --- View ---

func (m providerTUIModel) View() tea.View {
	var s strings.Builder
	s.WriteString("\n")

	switch m.step {
	case stepProvider:
		m.viewProvider(&s)
	case stepModel:
		m.viewModel(&s)
	case stepAPIKey:
		m.viewAPIKey(&s)
	}

	v := tea.NewView(s.String())
	v.AltScreen = true
	return v
}

func renderTabBar(active providerTab) string {
	tabs := []struct {
		label string
		tab   providerTab
	}{
		{"Official", tabOfficial},
		{"Custom", tabCustom},
		{"Manual", tabManual},
	}

	var parts []string
	for _, t := range tabs {
		if t.tab == active {
			parts = append(parts, tuiActiveTabStyle.Render("◉ "+t.label))
		} else {
			parts = append(parts, tuiInactiveTabStyle.Render("○ "+t.label))
		}
	}
	return "  " + strings.Join(parts, "    ")
}

func (m providerTUIModel) viewProvider(s *strings.Builder) {
	s.WriteString(renderTabBar(m.activeTab))
	s.WriteString("\n\n")

	switch m.activeTab {
	case tabOfficial:
		m.viewOfficialTab(s)
	case tabCustom:
		m.viewCustomTab(s)
	case tabManual:
		m.viewManualTab(s)
	}

	if m.formError != "" && !m.creatingCustom && !m.editingCustom && !m.inManualForm {
		s.WriteString(tuiErrorStyle.Render("  "+m.formError) + "\n")
	}
	s.WriteString("\n")
	if m.creatingCustom || m.editingCustom || m.inManualForm {
		s.WriteString(tuiHelpStyle.Render("  Enter Confirm · Esc Back"))
	} else if m.confirmingDelete {
		s.WriteString(tuiHelpStyle.Render("  y Confirm · n/Esc Cancel"))
	} else if m.activeTab == tabCustom && m.customIdx < len(m.customProviders) {
		s.WriteString(tuiHelpStyle.Render("  Enter Select · e Edit · d Delete · Tab/Arrow Navigate · Esc Cancel"))
	} else {
		s.WriteString(tuiHelpStyle.Render("  Enter to select · Tab/Arrow keys to navigate · Esc to cancel"))
	}
	s.WriteString("\n")
}

func (m providerTUIModel) viewOfficialTab(s *strings.Builder) {
	s.WriteString(tuiTitleStyle.Render("  Select a provider"))
	s.WriteString("\n\n")

	for i, p := range m.providers {
		isCursor := i == m.officialIdx
		s.WriteString(listCursorPrefix(isCursor) + renderListName(p.DisplayName, isCursor))
		if activeModel := m.officialProviderActiveModel(p); activeModel != "" {
			s.WriteString("  " + tuiDimStyle.Render("("+activeModel+")"))
		}
		s.WriteString("\n")
	}
}

func (m providerTUIModel) viewCustomTab(s *strings.Builder) {
	if m.creatingCustom || m.editingCustom {
		m.viewCustomProviderForm(s)
		return
	}

	s.WriteString(tuiTitleStyle.Render("  Select a provider"))
	s.WriteString("\n\n")

	for i, cp := range m.customProviders {
		isCursor := i == m.customIdx
		activeModel := m.customProviderActiveModel(cp)
		// userAdded here means "green highlight when selected" for user-managed rows.
		highlight := isCursor

		s.WriteString(listCursorPrefixForModel(isCursor, highlight))
		s.WriteString(renderModelName(cp.name, isCursor, highlight))
		if activeModel != "" {
			s.WriteString("  " + tuiDimStyle.Render("("+activeModel+")"))
		}
		s.WriteString("\n")
	}

	addIdx := len(m.customProviders)
	cursor := "    "
	if m.customIdx == addIdx {
		cursor = "  " + tuiCursorStyle.Render(tuiCursor) + " "
	}
	addLabel := "+ Add custom provider"
	if m.customIdx == addIdx {
		s.WriteString(cursor + tuiSelectedItemStyle.Render(addLabel))
	} else {
		s.WriteString(cursor + tuiDimStyle.Render(addLabel))
	}
	s.WriteString("\n")

	if m.confirmingDelete {
		s.WriteString("\n")
		prompt := fmt.Sprintf("  Delete %q?", m.deleteTargetName)
		// existingCfg is the config snapshot from TUI startup; it reflects
		// the on-disk active provider, not any in-session selection changes.
		if m.existingCfg != nil && m.existingCfg.isActiveCustomProvider(m.deleteTargetName) {
			prompt += " This is the active provider."
		}
		prompt += " (y/n)"
		s.WriteString(tuiSelectedItemStyle.Render(prompt))
		s.WriteString("\n")
	}
}

func (m providerTUIModel) viewCustomProviderForm(s *strings.Builder) {
	title := "  Add Custom Provider"
	if m.editingCustom {
		title = fmt.Sprintf("  Edit Custom Provider (%s)", m.editTargetName)
	}
	s.WriteString(tuiTitleStyle.Render(title))
	s.WriteString("\n\n")

	type field struct {
		label  string
		value  string
		active bool
	}

	fields := []field{
		{"Provider name", m.cpNameInput.Value(), m.cpStep == cpStepName},
		{"Protocol", cpProtocols[m.cpProtocolIdx], m.cpStep == cpStepProtocol},
	}
	if !m.cpAmbientProtocol() {
		fields = append(fields,
			field{"Base URL", m.cpURLInput.Value(), m.cpStep == cpStepBaseURL},
			field{"API Key", strings.Repeat("*", len(m.apiKeyInput.Value())), m.cpStep == cpStepAPIKey},
			field{"Auth Header", m.cpAuthInput.Value(), m.cpStep == cpStepAuthHeader},
		)
	}

	for _, f := range fields {
		if f.active {
			s.WriteString("  " + tuiSelectedItemStyle.Render(f.label+":") + "\n")
			switch m.cpStep {
			case cpStepName:
				s.WriteString("    " + m.cpNameInput.View() + "\n")
			case cpStepProtocol:
				for i, proto := range cpProtocols {
					if i == m.cpProtocolIdx {
						cur := "    " + tuiCursorStyle.Render(tuiCursor) + " "
						s.WriteString(cur + tuiSelectedItemStyle.Render(proto) + "\n")
					} else {
						cur := "      "
						s.WriteString(cur + tuiItemStyle.Render(proto) + "\n")
					}
				}
				if m.cpAmbientProtocol() {
					s.WriteString(tuiDimStyle.Render("    credentials come from the AWS chain; pin a region or profile with `ocr config set custom_providers."+m.cpNameInput.Value()+".aws_region <r>`") + "\n")
				}
			case cpStepBaseURL:
				s.WriteString("    " + m.cpURLInput.View() + "\n")
			case cpStepAPIKey:
				s.WriteString("    " + m.apiKeyInput.View() + "\n")
				if m.apiKeyMasked && m.apiKeyOriginal != "" {
					s.WriteString(tuiDimStyle.Render("    "+savedSecretReplaceHint(m.apiKeyOriginal)) + "\n")
				}
			case cpStepAuthHeader:
				s.WriteString("    " + m.cpAuthInput.View() + "\n")
			}
		} else {
			display := f.value
			if display == "" && f.label == "Auth Header" {
				display = "(Authorization)"
			}
			if display == "" {
				s.WriteString("  " + tuiDimStyle.Render(f.label+":") + "\n")
			} else {
				s.WriteString("  " + tuiDimStyle.Render(f.label+": "+display) + "\n")
			}
		}
	}

	if m.formError != "" {
		s.WriteString("\n")
		s.WriteString(tuiErrorStyle.Render("  " + m.formError))
		s.WriteString("\n")
	}
}

func (m providerTUIModel) viewManualTab(s *strings.Builder) {
	if !m.inManualForm {
		s.WriteString(tuiTitleStyle.Render("  Manual Configuration"))
		s.WriteString("\n\n")
		s.WriteString(tuiItemStyle.Render("  Configure LLM endpoint manually."))
		s.WriteString("\n")
		if m.existingCfg != nil && m.existingCfg.Llm.URL != "" {
			s.WriteString("\n")
			s.WriteString(tuiDimStyle.Render(fmt.Sprintf("  Current: %s (%s)", m.existingCfg.Llm.URL, m.existingCfg.Llm.Model)))
			s.WriteString("\n")
		}
		s.WriteString("\n")
		s.WriteString(tuiItemStyle.Render("  Press Enter to configure."))
		s.WriteString("\n")
		return
	}

	s.WriteString(tuiTitleStyle.Render("  Manual Configuration"))
	s.WriteString("\n\n")

	type field struct {
		label  string
		value  string
		active bool
	}

	fields := []field{
		{"URL", m.manualURLInput.Value(), m.manualStep == manualStepURL},
		{"Protocol", manualProtocols[m.manualProtocolIdx], m.manualStep == manualStepProtocol},
		{"Model", m.manualModelInput.Value(), m.manualStep == manualStepModel},
		{"Auth Token", strings.Repeat("*", len(m.manualTokenInput.Value())), m.manualStep == manualStepAuthToken},
		{"Auth Header", m.manualAuthHeaderInput.Value(), m.manualStep == manualStepAuthHeader},
	}

	for _, f := range fields {
		if f.active {
			s.WriteString("  " + tuiSelectedItemStyle.Render(f.label+":") + "\n")
			switch m.manualStep {
			case manualStepURL:
				s.WriteString("    " + m.manualURLInput.View() + "\n")
			case manualStepProtocol:
				for i, proto := range manualProtocols {
					if i == m.manualProtocolIdx {
						cur := "    " + tuiCursorStyle.Render(tuiCursor) + " "
						s.WriteString(cur + tuiSelectedItemStyle.Render(proto) + "\n")
					} else {
						cur := "      "
						s.WriteString(cur + tuiItemStyle.Render(proto) + "\n")
					}
				}
			case manualStepModel:
				s.WriteString("    " + m.manualModelInput.View() + "\n")
			case manualStepAuthToken:
				s.WriteString("    " + m.manualTokenInput.View() + "\n")
				if m.manualTokenMasked && m.manualTokenOriginal != "" {
					s.WriteString(tuiDimStyle.Render("    "+savedSecretReplaceHint(m.manualTokenOriginal)) + "\n")
				}
				if m.manualAuthTokenCmd() != "" {
					s.WriteString(tuiDimStyle.Render(keyCmdConfiguredHintLine("    ", "llm.auth_token_cmd")) + "\n")
				}
			case manualStepAuthHeader:
				s.WriteString("    " + m.manualAuthHeaderInput.View() + "\n")
			}
			// The error belongs to the field the user can still fix, so it sits
			// under the active input rather than below the whole form.
			if m.formError != "" {
				s.WriteString(tuiErrorStyle.Render("    "+m.formError) + "\n")
			}
		} else {
			display := f.value
			if display == "" && f.label == "Auth Header" {
				display = "(Authorization)"
			}
			if display == "" {
				s.WriteString("  " + tuiDimStyle.Render(f.label+":") + "\n")
			} else {
				s.WriteString("  " + tuiDimStyle.Render(f.label+": "+display) + "\n")
			}
		}
	}
}

func (m providerTUIModel) viewModel(s *strings.Builder) {
	s.WriteString(tuiTitleStyle.Render(fmt.Sprintf("  Select a model (%s)", m.modelProviderName())))
	s.WriteString("\n\n")

	models := m.models()

	for i, model := range models {
		isCursor := i == m.modelIdx
		if m.activeTab == tabOfficial {
			userAdded := m.isUserAddedOfficialModel(model)
			s.WriteString(listCursorPrefixForModel(isCursor, userAdded))
			s.WriteString(renderModelName(model, isCursor, userAdded))
		} else {
			// Custom tab: all models are user-managed; pass isCursor as userAdded
			// so green highlight applies only to the selected row (not registry semantics).
			s.WriteString(listCursorPrefixForModel(isCursor, isCursor))
			s.WriteString(renderModelName(model, isCursor, isCursor))
		}
		s.WriteString("\n")
	}

	customIdx := len(models)
	isCursor := m.modelIdx == customIdx
	customLabel := "Enter custom model name..."
	if isCursor {
		s.WriteString(listCursorPrefix(isCursor) + tuiSelectedItemStyle.Render(customLabel))
	} else {
		s.WriteString(listCursorPrefix(isCursor) + tuiDimStyle.Render(customLabel))
	}
	s.WriteString("\n")

	if m.customModel {
		s.WriteString("\n")
		s.WriteString("  " + m.modelInput.View())
		if m.formError != "" {
			s.WriteString("\n")
			s.WriteString("  " + tuiErrorStyle.Render(m.formError))
		}
		s.WriteString("\n")
	}

	s.WriteString("\n")

	if m.confirmingDeleteModel {
		s.WriteString("  " + tuiSelectedItemStyle.Render(fmt.Sprintf("Delete %q? (y/n)", m.deleteModelName)))
		s.WriteString("\n")
		s.WriteString(tuiHelpStyle.Render("  y Confirm · n/Esc Cancel"))
	} else if m.cursorOnDeletableModel() {
		s.WriteString(tuiHelpStyle.Render("  ↑/↓ Select  Enter Confirm  d Delete  Esc Back"))
	} else {
		s.WriteString(tuiHelpStyle.Render("  ↑/↓ Select  Enter Confirm  Esc Back"))
	}
	s.WriteString("\n")
}

func (m providerTUIModel) viewAPIKey(s *strings.Builder) {
	var title string
	if m.activeTab == tabCustom && m.customIdx < len(m.customProviders) {
		title = fmt.Sprintf("  Enter API Key (%s)", m.customProviders[m.customIdx].name)
	} else {
		provider := m.currentProvider()
		title = fmt.Sprintf("  Enter API Key (%s)", provider.DisplayName)
	}
	s.WriteString(tuiTitleStyle.Render(title))
	s.WriteString("\n\n")

	s.WriteString("  " + m.apiKeyInput.View())
	s.WriteString("\n")

	// When an API key is already saved, the input starts masked. Surface a
	// hint so the user knows typing or pasting will replace the saved key,
	// and show a short prefix fingerprint so they can sanity-check which key
	// is currently saved without exposing it.
	if m.apiKeyMasked && m.apiKeyOriginal != "" {
		s.WriteString("\n")
		s.WriteString(tuiDimStyle.Render(savedSecretReplaceHintLine(m.apiKeyOriginal)))
		s.WriteString("\n")
	}

	// Mirrors the env-var hint below: the step is already satisfied, so say so
	// rather than leaving an empty field that looks unconfigured.
	if m.apiKeyCmdForStep() != "" {
		s.WriteString("\n")
		s.WriteString(tuiDimStyle.Render(keyCmdConfiguredHintLine("  ", "api_key_cmd")))
		s.WriteString("\n")
	}

	if m.activeTab == tabOfficial {
		provider := m.currentProvider()
		if envKey := os.Getenv(provider.EnvVar); envKey != "" {
			s.WriteString("\n")
			hasSavedKey := m.apiKeyMasked && m.apiKeyOriginal != ""
			s.WriteString(tuiDimStyle.Render(officialAPIKeyEnvSetHintLine(provider.EnvVar, hasSavedKey)))
			s.WriteString("\n")
		} else {
			s.WriteString("\n")
			s.WriteString(tuiDimStyle.Render(fmt.Sprintf("  Tip: You can also set via env var %s", provider.EnvVar)))
			s.WriteString("\n")
		}
	}

	if m.formError != "" {
		s.WriteString("\n")
		s.WriteString(tuiErrorStyle.Render("  " + m.formError))
		s.WriteString("\n")
	}

	s.WriteString("\n")
	s.WriteString(tuiHelpStyle.Render("  Enter Confirm  Esc Back"))
	s.WriteString("\n")
}

// savedSecretFingerprintMinHiddenLen is the minimum number of runes that must
// sit between the visible prefix and suffix so the fingerprint does not expose
// the entire key (e.g. a 10-rune key with prefix 6 + suffix 4).
const savedSecretFingerprintMinHiddenLen = 5

// savedSecretFingerprintMinLen is the minimum trimmed secret length required
// before a fingerprint is shown. Shorter keys hide the parenthetical hint.
const savedSecretFingerprintMinLen = savedSecretFingerprintPrefixLen + savedSecretFingerprintSuffixLen + savedSecretFingerprintMinHiddenLen

// savedSecretFingerprintPrefixLen is how many leading runes to show.
const savedSecretFingerprintPrefixLen = 6

// savedSecretFingerprintSuffixLen is how many trailing runes to show.
const savedSecretFingerprintSuffixLen = 4

// savedSecretFingerprint returns a short fingerprint for display, e.g.
// "sk-a1b2...wxyz" (first 6 + "..." + last 4). Returns "" when the trimmed
// secret is shorter than savedSecretFingerprintMinLen runes.
func savedSecretFingerprint(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) < savedSecretFingerprintMinLen {
		return ""
	}
	prefix := string(runes[:savedSecretFingerprintPrefixLen])
	suffix := string(runes[len(runes)-savedSecretFingerprintSuffixLen:])
	return prefix + "..." + suffix
}

// savedSecretReplaceHint builds the replace hint text without leading indent.
func savedSecretReplaceHint(original string) string {
	hint := "Type or paste to replace the saved key."
	if fp := savedSecretFingerprint(original); fp != "" {
		hint += fmt.Sprintf("  (saved: %s)", fp)
	}
	return hint
}

func savedSecretReplaceHintLine(original string) string {
	return "  " + savedSecretReplaceHint(original)
}

func officialAPIKeyEnvSetHint(envVar string, hasSavedKey bool) string {
	if hasSavedKey {
		return fmt.Sprintf("$%s is set; used only when no key is saved here.", envVar)
	}
	return fmt.Sprintf("$%s is set. Leave empty to use it; enter a key here to override.", envVar)
}

func officialAPIKeyEnvSetHintLine(envVar string, hasSavedKey bool) string {
	return "  " + officialAPIKeyEnvSetHint(envVar, hasSavedKey)
}

// keyCmdConfiguredHint explains why this step accepts an empty field. A
// provider configured only by command renders a blank input -- the command line
// is not the secret, but it is also not the value being edited here -- so
// without this the user has no way to tell a credential is already wired up,
// and no way to know that leaving the field empty is the correct action.
// keyLabel names the config key so the hint points at what to edit instead.
//
// The command itself is deliberately not echoed. It is usually a bare reference
// (`op read op://...`), but nothing stops a user from inlining a secret into it
// (`VAULT_TOKEN=hvs.xxx vault kv get ...`), and this wizard masks every other
// credential it displays -- printing one user-authored string verbatim into
// screenshots and terminal recordings is the one hole in that. Naming the config
// key is what the hint is for and is enough to identify the command: there is
// exactly one per provider, so the user knows which value to go read or edit.
func keyCmdConfiguredHint(keyLabel string) string {
	return fmt.Sprintf("%s is set; leave empty to keep using it.", keyLabel)
}

func keyCmdConfiguredHintLine(indent, keyLabel string) string {
	return indent + keyCmdConfiguredHint(keyLabel)
}

// --- Styles ---

const tuiCursor = "▸"

var (
	tuiTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15"))

	tuiCursorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("12"))

	tuiSelectedItemStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("12"))

	tuiUserModelSelectedStyle = lipgloss.NewStyle().
					Bold(true).
					Foreground(lipgloss.Color("10"))

	tuiUserModelCursorStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("10"))

	tuiItemStyle = lipgloss.NewStyle()

	tuiDimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8"))

	tuiHelpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8"))

	tuiActiveTabStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("12"))

	tuiInactiveTabStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("8"))

	tuiErrorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("9"))
)

// --- Model-only TUI (for `ocr config model`) ---

type modelTUIConfig struct {
	Provider       llm.Provider
	CurrentModel   string
	RegistryModels []string
	ExistingCfg    *Config
	ConfigPath     string
	ProviderName   string
	IsCustom       bool
}

type modelTUIModel struct {
	width  int
	height int

	provider    llm.Provider
	models      []string
	modelIdx    int
	customModel bool
	modelInput  textinput.Model
	activeModel string

	registryModels   []string
	existingCfg      *Config
	configPath       string
	providerName     string
	isCustomProvider bool

	confirmingDeleteModel bool
	deleteModelName       string
	formError             string

	confirmed bool
	cancelled bool

	// savedInSession is true after a model add/delete was persisted during the session.
	savedInSession bool
}

// newModelTUI builds a model-only TUI for tests. It has no config path or existing
// config, so add/delete/persist operations are unavailable — use newModelTUIConfig
// in production (ocr config model). IsCustom follows whether the provider is a preset.
func newModelTUI(provider llm.Provider, currentModel string) modelTUIModel {
	registryModels := append([]string(nil), provider.Models...)
	isCustom := true
	if preset, ok := llm.LookupProvider(provider.Name); ok {
		isCustom = false
		registryModels = append([]string(nil), preset.Models...)
	}
	return newModelTUIConfig(modelTUIConfig{
		Provider:       provider,
		CurrentModel:   currentModel,
		ProviderName:   provider.Name,
		RegistryModels: registryModels,
		IsCustom:       isCustom,
	})
}

func newModelTUIConfig(cfg modelTUIConfig) modelTUIModel {
	mi := textinput.New()
	mi.Placeholder = "model name(s), comma-separated"
	mi.SetWidth(50)

	m := modelTUIModel{
		provider:         cfg.Provider,
		width:            80,
		height:           24,
		modelInput:       mi,
		activeModel:      cfg.CurrentModel,
		registryModels:   append([]string(nil), cfg.RegistryModels...),
		existingCfg:      cfg.ExistingCfg,
		configPath:       cfg.ConfigPath,
		providerName:     cfg.ProviderName,
		isCustomProvider: cfg.IsCustom,
	}

	if cfg.IsCustom {
		m.models = append([]string(nil), cfg.Provider.Models...)
	}

	if cfg.CurrentModel != "" {
		found := false
		models := m.displayModels()
		for i, model := range models {
			if model == cfg.CurrentModel {
				m.modelIdx = i
				found = true
				break
			}
		}
		if !found {
			m.modelIdx = len(models)
			m.modelInput.SetValue(cfg.CurrentModel)
		}
	}

	return m
}

func (m modelTUIModel) displayModels() []string {
	// Custom providers store the list in m.models (updated on add/delete).
	// Official providers derive the list from registry + config on each call.
	if m.isCustomProvider {
		return m.models
	}
	models := append([]string(nil), m.registryModels...)
	if m.existingCfg != nil && m.providerName != "" {
		if entry, ok := m.existingCfg.Providers[m.providerName]; ok {
			models = mergeModelLists(models, entry.Models)
		}
	}
	return models
}

func (m modelTUIModel) isUserAddedModel(name string) bool {
	if m.isCustomProvider {
		// Custom providers have no llm registry; every model comes from config and
		// is user-managed. List membership guards confirm against stale names.
		return llm.ModelListContains(m.displayModels(), name)
	}
	return isUserAddedOfficialModelName(name, m.providerName, m.registryModels, m.existingCfg)
}

func (m modelTUIModel) cursorOnUserAddedModel() bool {
	if m.confirmingDeleteModel {
		return false
	}
	models := m.displayModels()
	if m.modelIdx >= len(models) {
		return false
	}
	if m.isCustomProvider {
		return true
	}
	return m.isUserAddedModel(models[m.modelIdx])
}

func (m *modelTUIModel) adjustModelIdxAfterDelete() {
	m.syncModelsFromConfig()
	models := m.displayModels()
	if m.modelIdx >= len(models) {
		if len(models) > 0 {
			m.modelIdx = len(models) - 1
		} else {
			m.modelIdx = 0
		}
	}
}

// reloadConfigAfterSaveFailure reloads on-disk config so in-memory state matches
// persisted data after a failed save. Returns false when reload could not run.
func (m *modelTUIModel) reloadConfigAfterSaveFailure() bool {
	if m.configPath == "" {
		return false
	}
	reloaded, err := loadOrCreateConfig(m.configPath)
	if err != nil {
		return false
	}
	m.existingCfg = reloaded
	m.syncModelsFromConfig()
	return true
}

func (m *modelTUIModel) syncModelsFromConfig() {
	if !m.isCustomProvider || m.existingCfg == nil || m.providerName == "" {
		return
	}
	if entry, ok := m.existingCfg.CustomProviders[m.providerName]; ok {
		m.models = append([]string(nil), entry.Models...)
	}
}

func (m *modelTUIModel) refreshModelSelectionAfterAdd(name string) {
	models := m.displayModels()
	for i, model := range models {
		if model == name {
			m.modelIdx = i
			return
		}
	}
	if len(models) > 0 {
		m.modelIdx = len(models) - 1
	} else {
		m.modelIdx = 0
	}
}

// persistAddedModelName appends a model to the provider's Models list in config
// and saves to disk. It does not change the active model.
func (m *modelTUIModel) persistAddedModelName(name string) error {
	if name == "" {
		return fmt.Errorf("model name must not be empty")
	}
	if m.existingCfg == nil || m.providerName == "" {
		return fmt.Errorf("config not available")
	}
	if m.isCustomProvider {
		if m.existingCfg.CustomProviders == nil {
			m.existingCfg.CustomProviders = make(map[string]ProviderEntry)
		}
		entry := m.existingCfg.CustomProviders[m.providerName]
		prevEntry := cloneProviderEntry(entry)
		entry.Models = ensureModelInList(entry.Models, name)
		m.existingCfg.CustomProviders[m.providerName] = entry
		if m.configPath != "" {
			if err := saveConfig(m.configPath, m.existingCfg); err != nil {
				if !m.reloadConfigAfterSaveFailure() {
					m.existingCfg.CustomProviders[m.providerName] = prevEntry
					m.models = append([]string(nil), prevEntry.Models...)
				}
				return fmt.Errorf("failed to save models: %w", err)
			}
		}
		m.models = append([]string(nil), entry.Models...)
		m.savedInSession = true
		return nil
	}
	if m.existingCfg.Providers == nil {
		m.existingCfg.Providers = make(map[string]ProviderEntry)
	}
	entry := m.existingCfg.Providers[m.providerName]
	prevEntry := cloneProviderEntry(entry)
	entry.Models = ensureModelInList(entry.Models, name)
	m.existingCfg.Providers[m.providerName] = entry
	if m.configPath != "" {
		if err := saveConfig(m.configPath, m.existingCfg); err != nil {
			if !m.reloadConfigAfterSaveFailure() {
				m.existingCfg.Providers[m.providerName] = prevEntry
			}
			return fmt.Errorf("failed to save models: %w", err)
		}
	}
	m.savedInSession = true
	return nil
}

func (m modelTUIModel) Init() tea.Cmd {
	return nil
}

func (m modelTUIModel) isCustomItem(idx int) bool {
	return idx == len(m.displayModels())
}

func (m modelTUIModel) itemCount() int {
	return len(m.displayModels()) + 1
}

func (m modelTUIModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyPressMsg:
		key := msg.String()

		if m.confirmingDeleteModel {
			return m.updateDeleteModelConfirm(key)
		}

		if m.customModel {
			switch key {
			case "esc":
				m.customModel = false
				m.modelInput.Blur()
				m.modelInput.SetValue("")
				return m, nil
			case "enter":
				name := strings.TrimSpace(m.modelInput.Value())
				if name == "" {
					return m, nil
				}
				if llm.ModelListContains(m.displayModels(), name) {
					m.formError = fmt.Sprintf("Already in list: %s", name)
					return m, nil
				}
				m.formError = ""
				if err := m.persistAddedModelName(name); err != nil {
					m.formError = err.Error()
					return m, nil
				}
				m.customModel = false
				m.modelInput.Blur()
				m.modelInput.SetValue("")
				m.refreshModelSelectionAfterAdd(name)
				return m, nil
			default:
				var cmd tea.Cmd
				m.modelInput, cmd = m.modelInput.Update(msg)
				m.formError = ""
				return m, cmd
			}
		}

		switch key {
		case "ctrl+c", "esc":
			m.cancelled = true
			return m, tea.Quit
		case "enter":
			if m.isCustomItem(m.modelIdx) {
				m.customModel = true
				return m, m.modelInput.Focus()
			}
			m.confirmed = true
			return m, tea.Quit
		case "up", "k":
			if m.modelIdx > 0 {
				m.modelIdx--
			} else {
				m.modelIdx = m.itemCount() - 1
			}
			return m, nil
		case "down", "j":
			if m.modelIdx < m.itemCount()-1 {
				m.modelIdx++
			} else {
				m.modelIdx = 0
			}
			return m, nil
		case "d":
			if m.cursorOnUserAddedModel() {
				models := m.displayModels()
				m.confirmingDeleteModel = true
				m.deleteModelName = models[m.modelIdx]
			}
			return m, nil
		}

	default:
		if m.customModel {
			var cmd tea.Cmd
			m.modelInput, cmd = m.modelInput.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m *modelTUIModel) updateDeleteModelConfirm(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y", "Y":
		return m.confirmDeleteModel()
	case "n", "N", "esc":
		m.confirmingDeleteModel = false
		return *m, nil
	case "ctrl+c":
		m.cancelled = true
		return *m, tea.Quit
	}
	return *m, nil
}

func (m *modelTUIModel) confirmDeleteModel() (tea.Model, tea.Cmd) {
	if m.isCustomProvider {
		return m.confirmDeleteCustomProviderModel()
	}
	return m.confirmDeleteOfficialModel()
}

func (m *modelTUIModel) confirmDeleteCustomProviderModel() (tea.Model, tea.Cmd) {
	if !m.isUserAddedModel(m.deleteModelName) {
		m.confirmingDeleteModel = false
		return *m, nil
	}
	if m.existingCfg == nil || m.providerName == "" {
		m.confirmingDeleteModel = false
		return *m, nil
	}
	if m.existingCfg.CustomProviders == nil {
		m.existingCfg.CustomProviders = make(map[string]ProviderEntry)
	}
	prevEntry := cloneProviderEntry(m.existingCfg.CustomProviders[m.providerName])
	prevCfgModel := ""
	if m.existingCfg.isActiveProvider(m.providerName) {
		prevCfgModel = m.existingCfg.Model
	}
	entry := applyModelDeleteToEntry(m.existingCfg.CustomProviders[m.providerName], m.deleteModelName)
	clearCfgActiveModelIfDeleted(m.existingCfg, m.providerName, m.deleteModelName)
	m.existingCfg.CustomProviders[m.providerName] = entry
	if m.configPath != "" {
		if err := saveConfig(m.configPath, m.existingCfg); err != nil {
			if !m.reloadConfigAfterSaveFailure() {
				m.rollbackModelDelete(prevEntry, prevCfgModel)
			}
			m.formError = fmt.Sprintf("failed to save: %v", err)
			m.adjustModelIdxAfterDelete()
			m.confirmingDeleteModel = false
			return *m, nil
		}
	}
	m.adjustModelIdxAfterDelete()
	m.resetCustomModelInput()
	m.savedInSession = true
	m.confirmingDeleteModel = false
	return *m, nil
}

func (m *modelTUIModel) confirmDeleteOfficialModel() (tea.Model, tea.Cmd) {
	if !m.isUserAddedModel(m.deleteModelName) {
		m.confirmingDeleteModel = false
		return *m, nil
	}
	if m.existingCfg == nil || m.providerName == "" {
		m.confirmingDeleteModel = false
		return *m, nil
	}
	if m.existingCfg.Providers == nil {
		m.existingCfg.Providers = make(map[string]ProviderEntry)
	}
	prevEntry := cloneProviderEntry(m.existingCfg.Providers[m.providerName])
	prevCfgModel := ""
	if m.existingCfg.isActiveProvider(m.providerName) {
		prevCfgModel = m.existingCfg.Model
	}
	entry := applyModelDeleteToEntry(m.existingCfg.Providers[m.providerName], m.deleteModelName)
	clearCfgActiveModelIfDeleted(m.existingCfg, m.providerName, m.deleteModelName)
	m.existingCfg.Providers[m.providerName] = entry
	if m.configPath != "" {
		if err := saveConfig(m.configPath, m.existingCfg); err != nil {
			if !m.reloadConfigAfterSaveFailure() {
				m.rollbackModelDelete(prevEntry, prevCfgModel)
			}
			m.formError = fmt.Sprintf("failed to save: %v", err)
			m.adjustModelIdxAfterDelete()
			m.confirmingDeleteModel = false
			return *m, nil
		}
	}
	m.adjustModelIdxAfterDelete()
	m.resetCustomModelInput()
	m.savedInSession = true
	m.confirmingDeleteModel = false
	return *m, nil
}

func (m *modelTUIModel) resetCustomModelInput() {
	m.customModel = false
	m.modelInput.SetValue("")
	m.modelInput.Blur()
}

func (m modelTUIModel) selectedModel() string {
	if m.customModel || m.isCustomItem(m.modelIdx) {
		return m.modelInput.Value()
	}
	models := m.displayModels()
	if m.modelIdx < len(models) {
		return models[m.modelIdx]
	}
	return ""
}

func (m modelTUIModel) View() tea.View {
	var s strings.Builder
	s.WriteString("\n")
	s.WriteString(tuiTitleStyle.Render(fmt.Sprintf("  Select a model (%s)", m.provider.DisplayName)))
	s.WriteString("\n")
	if m.provider.BaseURL != "" {
		s.WriteString(tuiDimStyle.Render(fmt.Sprintf("  Base URL: %s", m.provider.BaseURL)))
		s.WriteString("\n")
	}
	s.WriteString("\n")

	models := m.displayModels()
	for i, model := range models {
		isCursor := i == m.modelIdx
		if m.isCustomProvider {
			// All models are user-managed; isCursor drives green highlight on selection.
			s.WriteString(listCursorPrefixForModel(isCursor, isCursor))
			s.WriteString(renderModelName(model, isCursor, isCursor))
		} else {
			userAdded := m.isUserAddedModel(model)
			s.WriteString(listCursorPrefixForModel(isCursor, userAdded))
			s.WriteString(renderModelName(model, isCursor, userAdded))
		}
		s.WriteString("\n")
	}

	customIdx := len(models)
	isCursor := m.modelIdx == customIdx
	customLabel := "Enter custom model name..."
	if isCursor {
		s.WriteString(listCursorPrefix(isCursor) + tuiSelectedItemStyle.Render(customLabel))
	} else {
		s.WriteString(listCursorPrefix(isCursor) + tuiDimStyle.Render(customLabel))
	}
	s.WriteString("\n")

	if m.customModel {
		s.WriteString("\n")
		s.WriteString("  " + m.modelInput.View())
		s.WriteString("\n")
	}

	if m.formError != "" {
		s.WriteString("\n")
		s.WriteString(tuiErrorStyle.Render("  " + m.formError))
		s.WriteString("\n")
	}

	s.WriteString("\n")

	if m.confirmingDeleteModel {
		s.WriteString("  " + tuiSelectedItemStyle.Render(fmt.Sprintf("Delete %q? (y/n)", m.deleteModelName)))
		s.WriteString("\n")
		s.WriteString(tuiHelpStyle.Render("  y Confirm · n/Esc Cancel"))
	} else if m.cursorOnUserAddedModel() {
		s.WriteString(tuiHelpStyle.Render("  ↑/↓ Select  Enter Confirm  d Delete  Esc Cancel"))
	} else {
		s.WriteString(tuiHelpStyle.Render("  ↑/↓ Select  Enter Confirm  Esc Cancel"))
	}
	s.WriteString("\n")

	v := tea.NewView(s.String())
	v.AltScreen = true
	return v
}
