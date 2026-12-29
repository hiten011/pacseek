package config

import (
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
)

// creates an empty config directory for a test and returns the path
func createConfigDir(t *testing.T) string {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := path.Join(os.Getenv("XDG_CONFIG_HOME"), "pacseek")
	assert.Nil(t, os.Mkdir(dir, 0755))
	return dir
}

func TestAiPrompt(t *testing.T) {
	dir := createConfigDir(t)
	file := path.Join(dir, "ai-prompt.md")

	// built-in
	p, err := AiPrompt()
	assert.Nil(t, err)
	assert.Contains(t, p, "Arch Linux")

	// customized
	assert.Nil(t, os.WriteFile(file, []byte("my prompt"), 0644))
	p, err = AiPrompt()
	assert.Nil(t, err)
	assert.Equal(t, "my prompt", p)

	// not readable
	assert.Nil(t, os.Remove(file))
	assert.Nil(t, os.Mkdir(file, 0755))
	_, err = AiPrompt()
	assert.NotNil(t, err)
}

func TestLoadAddsAiSettings(t *testing.T) {
	dir := createConfigDir(t)
	file := path.Join(dir, "config.json")

	// config file of a previous version
	assert.Nil(t, os.WriteFile(file, []byte(`{"MaxResults": 7}`), 0644))
	s, err := Load()
	assert.Nil(t, err)
	assert.Equal(t, 7, s.MaxResults)
	assert.Equal(t, Defaults().AiProvider, s.AiProvider)
	assert.Equal(t, Defaults().AiCommand, s.AiCommand)
	assert.Equal(t, Defaults().AiModel, s.AiModel)

	// customized
	assert.Nil(t, os.WriteFile(file, []byte(`{"AiProvider": "Claude API", "AiCommand": "gemini -p ''"}`), 0644))
	s, err = Load()
	assert.Nil(t, err)
	assert.Equal(t, "Claude API", s.AiProvider)
	assert.Equal(t, "gemini -p ''", s.AiCommand)

	// can't search the package lists
	assert.Nil(t, os.WriteFile(file, []byte(`{"AiCommand": "claude -p --safe-mode --tools \"\" --no-session-persistence"}`), 0644))
	s, err = Load()
	assert.Nil(t, err)
	assert.Equal(t, Defaults().AiCommand, s.AiCommand)
	assert.Contains(t, s.AiCommand, "--restricted")
}
