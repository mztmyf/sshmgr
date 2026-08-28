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

// Build information (set by Makefile ldflags)
var version = "dev"
var buildTime = "unknown"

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

// waitForEnter prompts user to press Enter before continuing
func waitForEnter(message string) {
	if message == "" {
		message = "Press Enter to continue..."
	}
	fmt.Printf("\n%s\n", message)
	fmt.Scanln()
}

// generateSSHKey creates a new SSH key pair automatically
func generateSSHKey() error {
	home, _ := os.UserHomeDir()
	keyPath := filepath.Join(home, ".ssh", "id_ed25519")
	pubKeyPath := keyPath + ".pub"

	fmt.Println("🔐 No SSH key found. Generating one automatically...")
	fmt.Println()

	// 检查是否已存在公钥（避免重复生成）
	if _, err := os.Stat(pubKeyPath); err == nil {
		fmt.Println("✓ SSH key already exists, skipping generation.")
		return nil
	}

	// 创建.ssh目录（如果不存在）
	sshDir := filepath.Dir(keyPath)
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		return fmt.Errorf("failed to create .ssh directory: %v", err)
	}

	// 生成SSH密钥
	fmt.Printf("Generating SSH key: %s\n", keyPath)
	fmt.Println("This will only take a moment...")
	fmt.Println()

	cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-f", keyPath, "-N", "",
		"-C", fmt.Sprintf("sshmgr@%s", getHostname()))
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to generate SSH key: %v", err)
	}

	fmt.Println()
	fmt.Println("✓ SSH key generated successfully!")
	fmt.Printf("  Private key: %s\n", keyPath)
	fmt.Printf("  Public key: %s\n", pubKeyPath)
	fmt.Println()

	// 显示公钥内容，方便用户复制
	if pubKeyContent, err := os.ReadFile(pubKeyPath); err == nil {
		fmt.Println("Your public key (for adding to ~/.ssh/authorized_keys):")
		fmt.Println("--------------------------------------------------------")
		fmt.Printf("%s\n", string(pubKeyContent))
		fmt.Println("--------------------------------------------------------")
	}

	return nil
}

// getHostname returns the system hostname
func getHostname() string {
	if hostname, err := os.Hostname(); err == nil {
		return hostname
	}
	return "local"
}

func sshConnect(s *Server) {
	if !hasSSHKey() {
		if err := generateSSHKey(); err != nil {
			fmt.Printf("Failed to generate SSH key: %v\n", err)
			fmt.Println("You can manually generate one with: ssh-keygen -t ed25519")
			waitForEnter("Press Enter to return...")
			return
		}
	}

	if !checkKeyAuth(s) {
		fmt.Printf("\nFirst time connecting to %s. Setting up passwordless login...\n", s.address())
		if err := copySSHKey(s); err != nil {
			fmt.Printf("ssh-copy-id failed: %v\n", err)
			waitForEnter("Press Enter to return...")
			return
		}
		fmt.Println("Passwordless login configured!")
	}

	cmd := exec.Command("ssh", "-p", strconv.Itoa(s.getPort()), s.address())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()

	waitForEnter("Press Enter to return...")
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
	formFields   []textinput.Model
	formIndex    int
	formTitle    string
	formDone     bool
	formActive   bool
	formError    string // 添加错误信息显示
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
	m.formError = "" // 清除之前的错误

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
				// 提交表单时进行验证
				m.formError = ""
				_, err := m.formToServer()
				if err != nil {
					m.formError = err.Error()
					return m, nil
				}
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

func (m *model) formToServer() (*Server, error) {
	name := strings.TrimSpace(m.formFields[0].Value())
	host := strings.TrimSpace(m.formFields[1].Value())
	user := strings.TrimSpace(m.formFields[2].Value())
	portStr := strings.TrimSpace(m.formFields[3].Value())

	// 验证必填字段
	if name == "" {
		return nil, fmt.Errorf("server name is required")
	}
	if host == "" {
		return nil, fmt.Errorf("host is required")
	}
	if user == "" {
		return nil, fmt.Errorf("user is required")
	}

	// 验证端口
	port := 22 // 默认端口
	if portStr != "" {
		var err error
		port, err = strconv.Atoi(portStr)
		if err != nil {
			return nil, fmt.Errorf("invalid port number: %v", err)
		}
		if port <= 0 || port > 65535 {
			return nil, fmt.Errorf("port must be between 1 and 65535")
		}
	}

	return &Server{
		Name: name,
		Host: host,
		User: user,
		Port: port,
	}, nil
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

		// 显示错误信息
		if m.formError != "" {
			b.WriteString(fmt.Sprintf("\n  Error: %s\n", m.formError))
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
			fmt.Printf("Version: %s (built: %s)\n", version, buildTime)
			fmt.Println()
			fmt.Printf("Config file: %s\n", cfgPath)
			fmt.Println()
			fmt.Println("Usage: sshmgr")
			fmt.Println()
			fmt.Println("TUI Key Bindings:")
			fmt.Println("  Enter    - Connect to selected server")
			fmt.Println("  a        - Add new server")
			fmt.Println("  e        - Edit selected server")
			fmt.Println("  d        - Delete selected server")
			fmt.Println("  q/Ctrl+C - Quit")
			return
		case "-v", "--version":
			fmt.Printf("sshmgr version %s (built: %s)\n", version, buildTime)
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
				s, err := result.formToServer()
				if err != nil {
					// 表单验证失败，重新进入TUI显示错误
					fmt.Printf("Form validation error: %v\n", err)
					waitForEnter("")
					continue
				}
				cfg.Servers = append(cfg.Servers, *s)
				if err := writeConfig(cfgPath, cfg); err != nil {
					fmt.Printf("Failed to save config: %v\n", err)
					waitForEnter("")
				}
			}

		case actionEdit:
			if result.formDone && result.selected != nil {
				newServer, err := result.formToServer()
				if err != nil {
					fmt.Printf("Invalid server configuration: %v\n", err)
					waitForEnter("")
					continue
				}
				for i, s := range cfg.Servers {
					if s.Name == result.selected.Name {
						cfg.Servers[i] = *newServer
						break
					}
				}
				if err := writeConfig(cfgPath, cfg); err != nil {
					fmt.Printf("Failed to save config: %v\n", err)
					waitForEnter("")
				}
			}

		case actionDelete:
			if result.selected != nil {
				for i, s := range cfg.Servers {
					if s.Name == result.selected.Name {
						cfg.Servers = append(cfg.Servers[:i], cfg.Servers[i+1:]...)
						break
					}
				}
				if err := writeConfig(cfgPath, cfg); err != nil {
					fmt.Printf("Failed to save config: %v\n", err)
					waitForEnter("")
				}
			}

		case actionNone:
			return
		}
	}
}
