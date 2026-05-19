package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"gopkg.in/yaml.v2"
)

// Server config
type Server struct {
	Name string `yaml:"name"`
	Host string `yaml:"host"`
	User string `yaml:"user"`
	Port int    `yaml:"port"`
}

func (s Server) getPort() int {
	if s.Port <= 0 {
		return 22
	}
	return s.Port
}

func (s *Server) address() string {
	return fmt.Sprintf("%s@%s", s.User, s.Host)
}

type Config struct {
	Servers []Server `yaml:"servers"`
}

func readConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func writeConfig(path string, cfg *Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// --- SSH logic ---

func findSSHPubKey() string {
	home, _ := os.UserHomeDir()
	for _, name := range []string{"id_ed25519.pub", "id_rsa.pub"} {
		p := filepath.Join(home, ".ssh", name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func hasSSHKey() bool {
	home, _ := os.UserHomeDir()
	for _, name := range []string{"id_ed25519", "id_rsa"} {
		if _, err := os.Stat(filepath.Join(home, ".ssh", name)); err == nil {
			return true
		}
	}
	return false
}

// checkKeyAuth tests if passwordless SSH works
func checkKeyAuth(s *Server) bool {
	cmd := exec.Command("ssh",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=5",
		"-o", "StrictHostKeyChecking=accept-new",
		"-p", strconv.Itoa(s.getPort()),
		s.address(), "true")
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run() == nil
}

// copySSHKey runs ssh-copy-id
func copySSHKey(s *Server) error {
	args := []string{"-p", strconv.Itoa(s.getPort()), s.address()}
	cmd := exec.Command("ssh-copy-id", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func sshConnect(s *Server) {
	if !hasSSHKey() {
		fmt.Println("\nNo SSH key found. Run: ssh-keygen -t ed25519")
		fmt.Println("Press Enter to return...")
		fmt.Scanln()
		return
	}

	if !checkKeyAuth(s) {
		fmt.Printf("\nFirst time connecting to %s. Setting up passwordless login...\n", s.address())
		if err := copySSHKey(s); err != nil {
			fmt.Printf("ssh-copy-id failed: %v\n", err)
			fmt.Println("Press Enter to return...")
			fmt.Scanln()
			return
		}
		fmt.Println("Passwordless login configured!")
	}

	cmd := exec.Command("ssh", "-p", strconv.Itoa(s.getPort()), s.address())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()

	fmt.Println("\nPress Enter to return...")
	fmt.Scanln()
}

// --- TUI ---

type serverItem Server

func (s serverItem) Title() string       { return s.Name }
func (s serverItem) Description() string { return fmt.Sprintf("%s@%s:%d", s.User, s.Host, Server(s).getPort()) }
func (s serverItem) FilterValue() string { return s.Name }

// action determines what to do after TUI exits
type action int

const (
	actionNone action = iota
	actionConnect
	actionAdd
	actionEdit
	actionDelete
)

type model struct {
	configPath string
	config     *Config
	list       list.Model
	act        action
	selected   *Server

	// form state
	formFields []textinput.Model
	formIndex  int
	formTitle  string
	formDone   bool
	formActive bool
}

func newModel(cfgPath string, cfg *Config) model {
	items := make([]list.Item, len(cfg.Servers))
	for i, s := range cfg.Servers {
		items[i] = serverItem(s)
	}

	l := list.New(items, list.NewDefaultDelegate(), 60, 20)
	l.Title = "SSH Servers"
	l.Styles.Title.MarginBottom(1)

	return model{
		configPath: cfgPath,
		config:     cfg,
		list:       l,
	}
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle form input
	if m.formActive && !m.formDone {
		return m.updateForm(msg)
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			m.act = actionNone
			return m, tea.Quit

		case "enter":
			if item, ok := m.list.SelectedItem().(serverItem); ok {
				s := Server(item)
				m.selected = &s
				m.act = actionConnect
				return m, tea.Quit
			}

		case "a":
			m.act = actionAdd
			m.startForm("Add Server", Server{})

		case "e":
			if item, ok := m.list.SelectedItem().(serverItem); ok {
				s := Server(item)
				m.act = actionEdit
				m.selected = &s
				m.startForm("Edit Server", s)
			}

		case "d":
			if item, ok := m.list.SelectedItem().(serverItem); ok {
				s := Server(item)
				m.selected = &s
				m.act = actionDelete
				return m, tea.Quit
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m *model) startForm(title string, s Server) {
	m.formTitle = title
	m.formActive = true
	m.formDone = false
	m.formIndex = 0

	portStr := ""
	if s.Port > 0 {
		portStr = strconv.Itoa(s.Port)
	}

	fields := []struct {
		placeholder string
		value       string
	}{
		{"Name", s.Name},
		{"Host", s.Host},
		{"User", s.User},
		{"Port (default 22)", portStr},
	}

	m.formFields = make([]textinput.Model, len(fields))
	for i, f := range fields {
		ti := textinput.New()
		ti.Placeholder = f.placeholder
		ti.SetValue(f.value)
		ti.CharLimit = 64
		m.formFields[i] = ti
	}
	m.formFields[0].Focus()
}

func (m *model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			m.formActive = false
			m.act = actionNone
			return m, tea.Quit
		case "enter":
			if m.formIndex < len(m.formFields)-1 {
				m.formFields[m.formIndex].Blur()
				m.formIndex++
				m.formFields[m.formIndex].Focus()
			} else {
				m.formDone = true
				m.formActive = false
				return m, tea.Quit
			}
			return m, nil
		case "tab", "shift+tab":
			m.formFields[m.formIndex].Blur()
			if msg.String() == "tab" {
				m.formIndex = (m.formIndex + 1) % len(m.formFields)
			} else {
				m.formIndex = (m.formIndex - 1 + len(m.formFields)) % len(m.formFields)
			}
			m.formFields[m.formIndex].Focus()
			return m, nil
		case "esc":
			m.formActive = false
			return m, nil
		}
	}

	m.formFields[m.formIndex], cmd = m.formFields[m.formIndex].Update(msg)
	return m, cmd
}

func (m *model) formToServer() Server {
	port, _ := strconv.Atoi(strings.TrimSpace(m.formFields[3].Value()))
	return Server{
		Name: strings.TrimSpace(m.formFields[0].Value()),
		Host: strings.TrimSpace(m.formFields[1].Value()),
		User: strings.TrimSpace(m.formFields[2].Value()),
		Port: port,
	}
}

func (m *model) View() string {
	if m.formActive && !m.formDone {
		var b strings.Builder
		b.WriteString(m.formTitle + "\n\n")
		labels := []string{"Name", "Host", "User", "Port"}
		for i, label := range labels {
			cursor := " "
			if i == m.formIndex {
				cursor = ">"
			}
			b.WriteString(fmt.Sprintf("  %s %s: %s\n", cursor, label, m.formFields[i].View()))
		}
		b.WriteString("\n  Tab=next  Esc=cancel  Enter=submit")
		return b.String()
	}

	return m.list.View() + "\n  Enter=connect  a=add  e=edit  d=delete  q=quit"
}

func defaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "sshmgr", "config.yaml")
}

func main() {
	cfgPath := defaultConfigPath()

	for _, arg := range os.Args[1:] {
		switch arg {
		case "-h", "--help":
			fmt.Println("sshmgr - SSH connection manager")
			fmt.Println()
			fmt.Printf("Config file: %s\n", cfgPath)
			fmt.Println()
			fmt.Println("Usage: sshmgr")
			return
		}
	}

	// Ensure config dir exists
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0755); err != nil {
		fmt.Printf("Failed to create config dir: %v\n", err)
		os.Exit(1)
	}

	cfg, err := readConfig(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			cfg = &Config{}
		} else {
			fmt.Printf("Failed to read config: %v\n", err)
			os.Exit(1)
		}
	}

	for {
		m := newModel(cfgPath, cfg)
		p := tea.NewProgram(&m)
		finalModel, _ := p.Run()
		result := finalModel.(*model)

		switch result.act {
		case actionConnect:
			if result.selected != nil {
				sshConnect(result.selected)
			}

		case actionAdd:
			if result.formDone {
				s := result.formToServer()
				if s.Name != "" && s.Host != "" {
					cfg.Servers = append(cfg.Servers, s)
					writeConfig(cfgPath, cfg)
				}
			}

		case actionEdit:
			if result.formDone && result.selected != nil {
				newServer := result.formToServer()
				for i, s := range cfg.Servers {
					if s.Name == result.selected.Name {
						cfg.Servers[i] = newServer
						break
					}
				}
				writeConfig(cfgPath, cfg)
			}

		case actionDelete:
			if result.selected != nil {
				for i, s := range cfg.Servers {
					if s.Name == result.selected.Name {
						cfg.Servers = append(cfg.Servers[:i], cfg.Servers[i+1:]...)
						break
					}
				}
				writeConfig(cfgPath, cfg)
			}

		case actionNone:
			return
		}
	}
}
