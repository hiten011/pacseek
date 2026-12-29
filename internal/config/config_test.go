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
	load := func(json string) *Settings {
		assert.Nil(t, os.WriteFile(file, []byte(json), 0644))
		s, err := Load()
		assert.Nil(t, err)
		return s
	}

	// nothing is set up for a config file of a previous version
	s := load(`{"MaxResults": 7}`)
	assert.Equal(t, 7, s.MaxResults)
	assert.Equal(t, "", s.AiProvider)
	assert.Equal(t, "", s.AiCommand)
	assert.Equal(t, "", s.AiModel)

	// saved settings stay
	s = load(`{"AiProvider": "Claude API", "AiModel": "claude-haiku-5-5"}`)
	assert.Equal(t, AiClaudeApi, s.AiProvider)
	assert.Equal(t, "claude-haiku-5-5", s.AiModel)
	s = load(`{"AiProvider": "AI command", "AiCommand": "gemini -p ''"}`)
	assert.Equal(t, AiCommandProvider, s.AiProvider)
	assert.Equal(t, "gemini -p ''", s.AiCommand)

	// the commands that used to be preset were never chosen by the user, we ask again
	for _, command := range []string{
		`claude -p --model sonnet --safe-mode --restricted --tools Grep --allowedTools Grep --no-session-persistence`,
		`claude -p --safe-mode --tools \"\" --no-session-persistence`,
	} {
		for _, provider := range []string{`"AiProvider": "AI command", `, ``} {
			s = load(`{` + provider + `"AiModel": "claude-sonnet-5-6", "AiCommand": "` + command + `"}`)
			assert.Equal(t, "", s.AiProvider, command)
			assert.Equal(t, "", s.AiModel)
			assert.Equal(t, "", s.AiCommand)
		}
	}
}

func TestAiKeys(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	file := path.Join(os.Getenv("XDG_CONFIG_HOME"), "pacseek", "ai-keys.json")

	assert.Equal(t, "", LoadAiKey(AiGemini))
	assert.Nil(t, SaveAiKey(AiGemini, "g-key"))
	assert.Nil(t, SaveAiKey(AiOwnApi, "own-key"))
	assert.Equal(t, "g-key", LoadAiKey(AiGemini))
	assert.Equal(t, "own-key", LoadAiKey(AiOwnApi))
	info, err := os.Stat(file)
	assert.Nil(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())

	// an empty key removes it
	assert.Nil(t, SaveAiKey(AiGemini, ""))
	assert.Equal(t, "", LoadAiKey(AiGemini))
	assert.Equal(t, "own-key", LoadAiKey(AiOwnApi))

	// a damaged file is not overwritten
	assert.Nil(t, os.WriteFile(file, []byte("{"), 0600))
	assert.NotNil(t, SaveAiKey(AiGemini, "g-key"))
}

func TestSaveAi(t *testing.T) {
	dir := createConfigDir(t)
	file := path.Join(dir, "config.json")
	read := func() string {
		b, err := os.ReadFile(file)
		assert.Nil(t, err)
		return string(b)
	}

	// no config file yet
	s := Defaults()
	s.AiProvider, s.AiModel = AiClaudeCli, "haiku"
	assert.Nil(t, s.SaveAi())
	saved, err := Load()
	assert.Nil(t, err)
	assert.Equal(t, AiClaudeCli, saved.AiProvider)

	// only the AI settings are changed
	assert.Nil(t, os.WriteFile(file, []byte(`{"MaxResults": 7, "ColorScheme": "Blue"}`), 0644))
	s.MaxResults, s.ColorScheme = 99, "Red"
	assert.Nil(t, s.SaveAi())
	assert.Contains(t, read(), `"MaxResults": 7`)
	assert.Contains(t, read(), `"ColorScheme": "Blue"`)
	assert.Contains(t, read(), `"AiModel": "haiku"`)

	// a damaged file is not overwritten
	assert.Nil(t, os.WriteFile(file, []byte("{"), 0644))
	assert.NotNil(t, s.SaveAi())
	assert.Equal(t, "{", read())
}
