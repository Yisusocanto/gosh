package tui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/Yisusocanto/gosh/internal/config"
	"github.com/Yisusocanto/gosh/internal/docker"
	"github.com/Yisusocanto/gosh/internal/sshclient"
)

type screenState int

const (
	screenProfiles screenState = iota
	screenConnecting
	screenWorkspace
)

type workspaceTab int

const (
	tabServices workspaceTab = iota
	tabLogs
	tabSystem
	tabConsole
)

type modalKind int

const (
	modalNone modalKind = iota
	modalConfirm
	modalProjectDir
	modalServerForm
	modalHelp
)

type toastKind int

const (
	toastInfo toastKind = iota
	toastSuccess
	toastError
)

type toastState struct {
	id   int
	kind toastKind
	text string
}

type confirmState struct {
	title       string
	description string
	commandHint string
	danger      bool
	onConfirm   func(*Model) tea.Cmd
}

// Options configures the root Bubble Tea application.
type Options struct {
	Ctx            context.Context
	Config         *config.Config
	ConfigPath     string
	DirectProfile  *config.ServerProfile
	PersistProfile bool
	Version        string
}

// Model is the root Bubble Tea v2 model for gosh.
type Model struct {
	ctx            context.Context
	cfg            *config.Config
	configPath     string
	persistProfile bool
	version        string

	styles Styles
	width  int
	height int

	screen   screenState
	tab      workspaceTab
	modal    modalKind
	quitting bool

	// Spinner and loading indicators.
	spinner  spinner.Model
	busy     bool
	busyText string

	// Toast feedback bar.
	toast    toastState
	toastSeq int

	// Profiles screen state.
	profileCursor int
	connectErr    string
	connectCancel context.CancelFunc
	connectingTo  config.ServerProfile

	// Add/Edit server form modal.
	formEditingName string
	formFocus       int
	formInputs      []textinput.Model
	formErr         string

	// Active SSH + Docker connection.
	activeProfile config.ServerProfile
	sshClient     *sshclient.Client
	dockerSvc     *docker.Service

	// Services tab state.
	containers    []docker.Container
	showAllDocker bool
	serviceCursor int
	servicesErr   string
	lastRefreshAt time.Time

	// Logs tab state.
	logViewport     viewport.Model
	logLines        []string
	logTarget       string
	logTargetIsComp bool
	logAllCompose   bool
	logFollow       bool
	logErr          string
	logStreamID     int
	logStreamCancel context.CancelFunc
	logStreamLines  <-chan string
	logStreamDone   <-chan error

	// System tab state.
	systemInfo   docker.SystemInfo
	systemLoaded bool
	systemErr    string

	// Console tab state.
	consoleViewport viewport.Model
	consoleInput    textinput.Model
	consoleBlocks   []string
	consoleHistory  []string
	consoleHistIdx  int
	consoleFocused  bool

	// Project path picker modal state.
	projectInput     textinput.Model
	discoveredProjs  []docker.DiscoveredProject
	discoverLoading  bool
	discoveredCursor int
	projectFocusList bool

	// Confirmation modal state.
	confirm confirmState
}

// New creates an initialized root Bubble Tea model.
func New(opts Options) *Model {
	if opts.Ctx == nil {
		opts.Ctx = context.Background()
	}
	if opts.Config == nil {
		opts.Config = &config.Config{Servers: []config.ServerProfile{}}
	}

	sp := spinner.New(
		spinner.WithSpinner(spinner.Dot),
		spinner.WithStyle(defaultStyles().StatusBusy),
	)

	logVP := viewport.New(viewport.WithWidth(80), viewport.WithHeight(20))
	logVP.SoftWrap = true

	consoleVP := viewport.New(viewport.WithWidth(80), viewport.WithHeight(18))
	consoleVP.SoftWrap = true

	consoleIn := textinput.New()
	consoleIn.Prompt = "$ "
	consoleIn.Placeholder = "Run a command inside project_dir (e.g. git status, ls -la, docker compose ps)..."
	consoleIn.CharLimit = 512

	projIn := textinput.New()
	projIn.Prompt = "📁 "
	projIn.Placeholder = "~/my-app/deploy or /srv/project"
	projIn.CharLimit = 256

	m := &Model{
		ctx:             opts.Ctx,
		cfg:             opts.Config,
		configPath:      opts.ConfigPath,
		persistProfile:  opts.PersistProfile,
		version:         opts.Version,
		styles:          defaultStyles(),
		width:           110,
		height:          34,
		screen:          screenProfiles,
		tab:             tabServices,
		spinner:         sp,
		logViewport:     logVP,
		consoleViewport: consoleVP,
		consoleInput:    consoleIn,
		consoleHistIdx:  -1,
		projectInput:    projIn,
	}

	// Highlight default profile initially.
	for i, s := range m.cfg.Servers {
		if strings.EqualFold(s.Name, m.cfg.DefaultServer) {
			m.profileCursor = i
			break
		}
	}

	if opts.DirectProfile != nil {
		m.connectingTo = *opts.DirectProfile
		m.screen = screenConnecting
	}

	return m
}

// Init kicks off initial animations and auto-connects when a direct profile was requested.
func (m *Model) Init() tea.Cmd {
	if m.screen == screenConnecting {
		return tea.Batch(m.spinner.Tick, m.beginConnect(m.connectingTo))
	}
	return m.spinner.Tick
}

// Cleanup releases all active SSH connections and background streams.
func (m *Model) Cleanup() {
	m.stopLogStream()
	if m.connectCancel != nil {
		m.connectCancel()
		m.connectCancel = nil
	}
	if m.sshClient != nil {
		_ = m.sshClient.Close()
		m.sshClient = nil
	}
	m.dockerSvc = nil
}

func (m *Model) beginConnect(profile config.ServerProfile) tea.Cmd {
	m.Cleanup()
	m.connectingTo = profile
	m.connectErr = ""
	m.screen = screenConnecting
	m.busy = true
	m.busyText = "Connecting..."

	connCtx, cancel := context.WithCancel(m.ctx)
	m.connectCancel = cancel
	return connectCmd(connCtx, profile)
}

func (m *Model) disconnectToProfiles() {
	m.Cleanup()
	m.containers = nil
	m.logLines = nil
	m.logViewport.SetContent("")
	m.consoleBlocks = nil
	m.consoleViewport.SetContent("")
	m.systemLoaded = false
	m.servicesErr = ""
	m.busy = false
	m.busyText = ""
	m.modal = modalNone
	m.tab = tabServices
	m.screen = screenProfiles
}

func (m *Model) stopLogStream() {
	if m.logStreamCancel != nil {
		m.logStreamCancel()
		m.logStreamCancel = nil
	}
	m.logStreamLines = nil
	m.logStreamDone = nil
	m.logFollow = false
	m.logStreamID++
}

func (m *Model) setToast(kind toastKind, text string) tea.Cmd {
	m.toastSeq++
	m.toast = toastState{
		id:   m.toastSeq,
		kind: kind,
		text: text,
	}
	return clearToastAfterCmd(m.toastSeq, 5*time.Second)
}

func (m *Model) selectedContainer() (docker.Container, bool) {
	if len(m.containers) == 0 || m.serviceCursor < 0 || m.serviceCursor >= len(m.containers) {
		return docker.Container{}, false
	}
	return m.containers[m.serviceCursor], true
}

func (m *Model) currentProjectDir() string {
	if m.dockerSvc != nil {
		return m.dockerSvc.ProjectDir()
	}
	return m.activeProfile.EffectiveProjectDir()
}

func (m *Model) currentComposeFile() string {
	if m.dockerSvc != nil {
		return m.dockerSvc.ComposeFile()
	}
	return m.activeProfile.ComposeFile
}

func (m *Model) resizeComponents() {
	innerW := max(40, m.width-6)
	bodyH := max(10, m.height-11)

	m.logViewport.SetWidth(innerW)
	m.logViewport.SetHeight(max(6, bodyH-4))

	m.consoleViewport.SetWidth(innerW)
	m.consoleViewport.SetHeight(max(6, bodyH-6))
	m.consoleInput.SetWidth(max(20, innerW-6))

	m.projectInput.SetWidth(max(24, min(64, m.width-16)))
	for i := range m.formInputs {
		m.formInputs[i].SetWidth(max(24, min(54, m.width-20)))
	}
}

func (m *Model) initServerForm(existing *config.ServerProfile) {
	placeholders := []string{
		"e.g. production",
		"e.g. 203.0.113.10 or 203.0.113.10:22",
		"e.g. ubuntu or azureuser",
		"e.g. id_ed25519 or ~/.ssh/my_key (optional with agent)",
		"e.g. ~/my-app/deploy or /srv/app",
		"e.g. docker-compose.prod.yml (optional)",
	}
	values := make([]string, len(placeholders))
	m.formEditingName = ""
	if existing != nil {
		m.formEditingName = existing.Name
		values[0] = existing.Name
		values[1] = existing.Host
		values[2] = existing.User
		values[3] = existing.PrivateKey
		values[4] = existing.ProjectDir
		values[5] = existing.ComposeFile
	}

	inputs := make([]textinput.Model, len(placeholders))
	for i, ph := range placeholders {
		ti := textinput.New()
		ti.Placeholder = ph
		ti.Prompt = ""
		ti.CharLimit = 256
		ti.SetValue(values[i])
		ti.SetWidth(max(24, min(54, m.width-20)))
		if i == 0 {
			ti.Focus()
		}
		inputs[i] = ti
	}
	m.formInputs = inputs
	m.formFocus = 0
	m.formErr = ""
	m.modal = modalServerForm
}
