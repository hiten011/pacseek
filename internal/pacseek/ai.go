package pacseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/moson-mo/pacseek/internal/config"
	"github.com/moson-mo/pacseek/internal/util"
)

const (
	aiTimeout    = 2 * time.Minute
	aiMaxResults = 20
	aiMaxPicks   = 3
	aiMaxTurns   = 10
)

// aiPick is a package that has been chosen by the AI
type aiPick struct {
	Name   string
	Reason string
}

// a line with "name | reason". List markers, tables, repository names and markdown formatting are tolerated, code fences (```bash) are not names
var aiAnswerRegex = regexp.MustCompile("(?m)^[ \t|]*(?:(?:[-*•]|[0-9]+[.)])[ \t]+)?[`*]{0,2}(?:[a-z0-9-]+/)?([a-zA-Z0-9@_+][a-zA-Z0-9@._+-]*)[`*]{0,2}[ \t]*(?:\\|[ \t]*(.*?))?[ \t\r|]*$")

// agy searches the lists with shell commands and can't ask for permission here. This lets it run them, but only in its sandbox:
// no network, and no access to files outside of our copies and the temp folders
const agySettings = `{"toolPermission":"proceed-in-sandbox","enableTerminalSandbox":true}`

// asks the configured AI for packages, best match first. "dir" contains the package lists
func askAi(conf *config.Settings, shell, dir string, installed []string, text string) ([]aiPick, error) {
	prompt, err := config.AiPrompt()
	if err != nil {
		return nil, err
	}
	input := "Installed packages:\n" + strings.Join(installed, " ") + "\n\nRequest:\n" + text

	answer, err := sendAi(conf, aiKey(conf.AiProvider), shell, dir, prompt, input, aiTimeout)
	if err != nil {
		return nil, err
	}

	return parseAiAnswer(answer), nil
}

// the environment variable that is used when no API key has been saved
var aiKeyVariables = map[string]string{
	config.AiClaudeApi: "ANTHROPIC_API_KEY",
	config.AiGemini:    "GEMINI_API_KEY",
}

func aiKey(provider string) string {
	if key := config.LoadAiKey(provider); key != "" {
		return key
	}
	return aiKeyFromEnv(provider)
}

func aiKeyFromEnv(provider string) string {
	return os.Getenv(aiKeyVariables[provider])
}

// sends a request to the configured AI and returns the answer
func sendAi(conf *config.Settings, key, shell, dir, system, text string, timeout time.Duration) (string, error) {
	provider := conf.AiProvider
	input := strings.TrimPrefix(system+"\n\n"+text, "\n\n")

	switch provider {
	case config.AiCommandProvider:
		if conf.AiCommand == "" {
			return "", errors.New("AI command: no command set")
		}
		return runAiCommand(shell, conf.AiCommand, dir, input, timeout)
	case config.AiClaudeCli:
		argv, stdin := aiCliArgs(conf, input)
		return runAiProgram(provider, argv, dir, stdin, timeout)
	case config.AiAgy:
		// agy has no read-only mode and may change files in its folder, so it gets copies which we throw away
		copies, err := copyPackageLists(dir)
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(copies)
		argv, stdin := aiCliArgs(conf, input)
		return runAiProgram(provider, argv, copies, stdin, timeout)
	case config.AiClaudeApi, config.AiGemini, config.AiOwnApi:
		// checked below
	default:
		return "", errors.New("AI search is not set up")
	}

	if variable := aiKeyVariables[provider]; variable != "" && key == "" {
		return "", errors.New(provider + ": no API key, set one in the AI setup or in " + variable)
	}
	if conf.AiModel == "" {
		return "", errors.New(provider + ": no model set")
	}
	switch provider {
	case config.AiClaudeApi:
		return askClaude(UrlClaudeApi, key, conf.AiModel, dir, system, text, timeout)
	case config.AiGemini:
		return askOpenAi(provider, UrlGeminiApi, key, conf.AiModel, dir, system, text, timeout)
	}

	u, err := url.Parse(conf.AiUrl)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New(provider + ": the URL has to start with http:// or https://")
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme == "http" && key != "" && !local {
		return "", errors.New(provider + ": not sending the API key over plain http, use https")
	}
	return askOpenAi(provider, conf.AiUrl, key, conf.AiModel, dir, system, text, timeout)
}

// returns the command of a CLI provider and what it gets on stdin
func aiCliArgs(conf *config.Settings, input string) ([]string, string) {
	model := []string{}
	if conf.AiModel != "" {
		model = []string{"--model", conf.AiModel}
	}

	if conf.AiProvider == config.AiAgy {
		// "accept-edits" overrides "auto", which runs shell commands without asking
		// shortcut: agy takes the prompt as an argument, other local users can see it in the process list and it is limited
		// to 128 KiB. Use its stream-json input once that can be tried with agy
		argv := append([]string{"agy", "--mode", "accept-edits", "--settings", agySettings}, model...)
		return append(argv, "-p", input), ""
	}

	// no web access and it can only read the folder with the package lists
	argv := append([]string{"claude", "-p"}, model...)
	return append(argv, "--safe-mode", "--restricted", "--tools", "Grep", "--allowedTools", "Grep", "--no-session-persistence"), input
}

// copies the package lists into a new temporary folder
func copyPackageLists(dir string) (string, error) {
	copies, err := os.MkdirTemp("", "pacseek-ai-*")
	if err != nil {
		return "", err
	}
	for _, file := range []string{officialList, aurList} {
		b, err := os.ReadFile(path.Join(dir, file))
		if errors.Is(err, os.ErrNotExist) { // no AUR list when the AUR is disabled, none for a test
			continue
		}
		if err == nil {
			err = os.WriteFile(path.Join(copies, file), b, 0600)
		}
		if err != nil {
			os.RemoveAll(copies)
			return "", err
		}
	}
	return copies, nil
}

// runs a command of the user that reads our request from stdin and prints the answer
func runAiCommand(shell, command, dir, input string, timeout time.Duration) (string, error) {
	return runAiProgram("AI command", []string{shell, "-c", command}, dir, input, timeout)
}

// runs a program and returns what it prints. "name" is used in error messages
func runAiProgram(name string, argv []string, dir, input string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// don't wait for child processes that keep running after a timeout
	cmd.WaitDelay = time.Second

	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errors.New(name + ": no answer within " + timeout.String())
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		// some tools give the reason on stdout and only warnings on stderr
		out := strings.TrimSpace(strings.TrimSpace(stderr.String()) + "\n" + strings.TrimSpace(stdout.String()))
		if out == "" {
			out = err.Error()
		}
		return "", errors.New(name + ": " + out)
	}
	// some tools report problems like a missing permission without failing
	if out := strings.TrimSpace(stderr.String()); out != "" && strings.TrimSpace(stdout.String()) == "" {
		return "", errors.New(name + ": " + out)
	}

	return stdout.String(), nil
}

// response of the Claude API
type claudeResponse struct {
	Content    []json.RawMessage `json:"content"`
	StopReason string            `json:"stop_reason"`
	Error      struct {
		Message string `json:"message"`
	} `json:"error"`
}

// asks the Claude API and returns the answer. The API can't read our package lists, so we search them on its behalf
func askClaude(apiUrl, apiKey, model, dir, prompt, text string, timeout time.Duration) (string, error) {
	if apiKey == "" {
		return "", errors.New("Claude API: no API key, set one in the AI setup or in ANTHROPIC_API_KEY")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	messages := []map[string]any{{"role": "user", "content": text}}
	for i := 0; i < aiMaxTurns; i++ {
		r, err := callClaude(ctx, apiUrl, apiKey, map[string]any{
			"model":         model,
			"max_tokens":    16000,
			"system":        prompt,
			"messages":      messages,
			"cache_control": map[string]string{"type": "ephemeral"},
			"tools": []map[string]any{{
				"name":         "Grep",
				"description":  grepDescription,
				"input_schema": grepSchema(),
			}},
		})
		if err != nil {
			return "", err
		}
		if r.StopReason == "refusal" {
			return "", errors.New("Claude API: the request was declined, try to describe it differently")
		}

		answer := ""
		results := []map[string]any{}
		for _, raw := range r.Content {
			var c struct {
				Type  string `json:"type"`
				Text  string `json:"text"`
				ID    string `json:"id"`
				Input struct {
					Pattern string `json:"pattern"`
					File    string `json:"file"`
				} `json:"input"`
			}
			if err = json.Unmarshal(raw, &c); err != nil {
				return "", err
			}
			answer += c.Text
			if c.Type == "tool_use" {
				result := map[string]any{"type": "tool_result", "tool_use_id": c.ID}
				result["content"], err = searchPackageList(dir, c.Input.File, c.Input.Pattern)
				if err != nil {
					result["content"] = err.Error()
					result["is_error"] = true
				}
				results = append(results, result)
			}
		}
		if r.StopReason != "tool_use" {
			return answer, nil
		}
		messages = append(messages,
			map[string]any{"role": "assistant", "content": r.Content},
			map[string]any{"role": "user", "content": results})
	}

	return "", errors.New("Claude API: too many searches without an answer")
}

const grepDescription = "Searches a package list with a regular expression (RE2), ignoring case. Returns up to 50 matching lines."

// parameters of our search tool
func grepSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"pattern": map[string]any{"type": "string"},
			"file":    map[string]any{"type": "string", "enum": []string{officialList, aurList}},
		},
		"required": []string{"pattern", "file"},
	}
}

// asks an API with the format of OpenAI (Gemini, Ollama, OpenRouter, ...) and returns the answer
func askOpenAi(name, apiUrl, apiKey, model, dir, prompt, text string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	apiUrl = strings.TrimSuffix(strings.TrimRight(apiUrl, "/"), "/chat/completions") + "/chat/completions"

	messages := []any{}
	if prompt != "" {
		messages = append(messages, map[string]any{"role": "system", "content": prompt})
	}
	messages = append(messages, map[string]any{"role": "user", "content": text})

	for i := 0; i < aiMaxTurns; i++ {
		message, err := callOpenAi(ctx, apiUrl, apiKey, map[string]any{
			"model":    model,
			"messages": messages,
			"tools": []map[string]any{{
				"type":     "function",
				"function": map[string]any{"name": "Grep", "description": grepDescription, "parameters": grepSchema()},
			}},
		})
		if err != nil {
			return "", errors.New(name + ": " + err.Error())
		}

		var m struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Function struct {
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		}
		if err = json.Unmarshal(message, &m); err != nil {
			return "", errors.New(name + ": " + err.Error())
		}
		if len(m.ToolCalls) == 0 {
			return m.Content, nil
		}

		// sent back as it is, it may contain fields that the API wants to see again
		messages = append(messages, message)
		for _, call := range m.ToolCalls {
			var input struct {
				Pattern string `json:"pattern"`
				File    string `json:"file"`
			}
			result := ""
			err = json.Unmarshal([]byte(call.Function.Arguments), &input)
			if err == nil {
				result, err = searchPackageList(dir, input.File, input.Pattern)
			}
			if err != nil {
				result = "Error: " + err.Error()
			}
			messages = append(messages, map[string]any{"role": "tool", "tool_call_id": call.ID, "content": result})
		}
	}

	return "", errors.New(name + ": too many searches without an answer")
}

// sends a request to an OpenAI compatible API and returns the message of the AI
func callOpenAi(ctx context.Context, apiUrl, apiKey string, body map[string]any) (json.RawMessage, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", apiUrl, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "pacseek/"+version)
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()

	b, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		return nil, err
	}
	if r.StatusCode != http.StatusOK {
		// APIs don't agree on how to report errors
		if match := apiErrorRegex.FindSubmatch(b); match != nil {
			var message string
			if json.Unmarshal(match[1], &message) == nil {
				return nil, errors.New(message)
			}
		}
		return nil, errors.New(r.Status)
	}

	var a struct {
		Choices []struct {
			Message json.RawMessage `json:"message"`
		} `json:"choices"`
	}
	if err = json.Unmarshal(b, &a); err != nil {
		return nil, err
	}
	if len(a.Choices) == 0 {
		return nil, errors.New("no answer")
	}
	return a.Choices[0].Message, nil
}

// the text of "message": "..." or "error": "..."
var apiErrorRegex = regexp.MustCompile(`"(?:message|error)"\s*:\s*("(?:[^"\\]|\\.)*")`)

// sends a request to the Claude API
func callClaude(ctx context.Context, apiUrl, apiKey string, body map[string]any) (*claudeResponse, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", apiUrl, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "pacseek/"+version)
	req.Header.Set("anthropic-version", "2026-10-21")
	req.Header.Set("x-api-key", apiKey)

	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}

	defer r.Body.Close()

	var a claudeResponse
	err = json.NewDecoder(r.Body).Decode(&a)
	if a.Error.Message != "" {
		return nil, errors.New("Claude API: " + a.Error.Message)
	}
	if r.StatusCode != http.StatusOK {
		return nil, errors.New("Claude API: " + r.Status)
	}
	return &a, err
}

// extracts the packages from an AI answer
func parseAiAnswer(answer string) []aiPick {
	picks := []aiPick{}
	names := []string{}
	for _, match := range aiAnswerRegex.FindAllStringSubmatch(answer, -1) {
		if !util.SliceContains(names, match[1]) {
			names = append(names, match[1])
			picks = append(picks, aiPick{Name: match[1], Reason: match[2]})
		}
	}

	return picks
}

// returns the picks that exist. Installed packages come first, the rest stays in the order of the AI
func rankPackages(picks []aiPick, infos []InfoRecord, max int) []Package {
	packages := []Package{}
	for _, pick := range picks {
		var best *InfoRecord
		installed := false
		for i, info := range infos {
			if info.Name != pick.Name {
				continue
			}
			installed = installed || info.LocalVersion != ""
			// prefer repositories, then AUR, then local
			if best == nil || best.Source == "local" || (best.Source == "AUR" && info.Source != "local") {
				best = &infos[i]
			}
		}
		if best == nil {
			continue
		}

		pkg := Package{
			Name:         best.Name,
			Source:       best.Source,
			IsInstalled:  installed,
			LastModified: best.LastModified,
			Popularity:   best.Popularity,
			Votes:        best.NumVotes,
			Reason:       pick.Reason,
		}
		if len(packages) < aiMaxPicks {
			pkg.Pick = len(packages) + 1
		}
		// same as for a normal search: repository packages are the most popular ones
		if pkg.Source != "AUR" {
			pkg.Popularity = math.MaxFloat64
			pkg.Votes = math.MaxInt
		}
		packages = append(packages, pkg)
		if len(packages) >= max {
			break
		}
	}

	sort.SliceStable(packages, func(i, j int) bool {
		return packages[i].IsInstalled && !packages[j].IsInstalled
	})

	return packages
}
