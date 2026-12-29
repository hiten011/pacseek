package config

import (
	"encoding/json"
	"os"
	"path"
)

// ways to reach an AI for the AI search. An empty provider means that none has been set up
const (
	AiAgy       = "Antigravity CLI"
	AiGemini    = "Gemini API"
	AiClaudeApi = "Claude API"
	AiClaudeCli = "Claude CLI"
	AiOwnApi    = "Own API"
	// the value of the first version, so that saved settings keep working
	AiCommandProvider = "AI command"
)

// AiProviders returns the available providers for the AI search
func AiProviders() []string {
	return []string{AiAgy, AiGemini, AiClaudeApi, AiClaudeCli, AiOwnApi, AiCommandProvider}
}

// API keys are not stored in config.json, other users can read that file
func aiKeys() (string, map[string]string, error) {
	confPath, err := os.UserConfigDir()
	if err != nil {
		return "", nil, err
	}
	file := path.Join(confPath, "pacseek", "ai-keys.json")

	keys := map[string]string{}
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return file, keys, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &keys)
	}
	return file, keys, err
}

// LoadAiKey returns the saved API key of a provider, or an empty string
func LoadAiKey(provider string) string {
	_, keys, err := aiKeys()
	if err != nil {
		return ""
	}
	return keys[provider]
}

// SaveAiKey saves the API key of a provider. An empty key removes it
func SaveAiKey(provider, key string) error {
	file, keys, err := aiKeys()
	if err != nil {
		return err
	}
	if key == "" {
		delete(keys, provider)
	} else {
		keys[provider] = key
	}

	b, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(path.Dir(file), 0755); err != nil {
		return err
	}
	// a new file is only readable by us from the start, an old one gets fixed before we write to it
	if err = os.Chmod(file, 0600); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(file, b, 0600)
}

// SaveAi saves the AI settings and leaves the rest of the config file as it is
func (s *Settings) SaveAi() error {
	confPath, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path.Join(confPath, "pacseek", "config.json"))
	if os.IsNotExist(err) {
		return s.Save()
	}
	if err != nil {
		return err
	}

	values := map[string]any{}
	if err = json.Unmarshal(b, &values); err != nil {
		return err
	}
	values["AiProvider"], values["AiModel"], values["AiUrl"], values["AiCommand"] = s.AiProvider, s.AiModel, s.AiUrl, s.AiCommand

	b, err = json.MarshalIndent(values, "", "	")
	if err != nil {
		return err
	}
	return os.WriteFile(path.Join(confPath, "pacseek", "config.json"), b, 0644)
}
