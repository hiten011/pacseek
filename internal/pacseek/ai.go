package pacseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"os/exec"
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

// asks the configured AI for packages, best match first. "dir" contains the package lists
func askAi(conf *config.Settings, shell, dir string, installed []string, text string) ([]aiPick, error) {
	prompt, err := config.AiPrompt()
	if err != nil {
		return nil, err
	}
	input := "Installed packages:\n" + strings.Join(installed, " ") + "\n\nRequest:\n" + text

	var answer string
	if conf.AiProvider == "Claude API" {
		answer, err = askClaude(UrlClaudeApi, os.Getenv("ANTHROPIC_API_KEY"), conf.AiModel, dir, prompt, input, aiTimeout)
	} else {
		answer, err = runAiCommand(shell, conf.AiCommand, dir, prompt+"\n\n"+input, aiTimeout)
	}
	if err != nil {
		return nil, err
	}

	return parseAiAnswer(answer), nil
}

// runs a command that reads our request from stdin and prints the answer
func runAiCommand(shell, command, dir, input string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, shell, "-c", command)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// don't wait for child processes that keep running after a timeout
	cmd.WaitDelay = time.Second

	err := cmd.Run()
	if ctx.Err() != nil {
		return "", errors.New("AI command: no answer within " + timeout.String())
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		for _, out := range []string{stderr.String(), stdout.String(), err.Error()} {
			if out = strings.TrimSpace(out); out != "" {
				return "", errors.New("AI command: " + out)
			}
		}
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
		return "", errors.New("Claude API: environment variable ANTHROPIC_API_KEY is not set")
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
				"name":        "Grep",
				"description": "Searches a package list with a regular expression (RE2), ignoring case. Returns up to 50 matching lines.",
				"input_schema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pattern": map[string]any{"type": "string"},
						"file":    map[string]any{"type": "string", "enum": []string{officialList, aurList}},
					},
					"required": []string{"pattern", "file"},
				},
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
