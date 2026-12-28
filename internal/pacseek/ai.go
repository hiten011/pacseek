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
	"strings"
	"time"

	"github.com/moson-mo/pacseek/internal/config"
	"github.com/moson-mo/pacseek/internal/util"
)

const (
	aiTimeout    = 2 * time.Minute
	aiMaxResults = 10
)

// a line with nothing but a package name. List markers and markdown formatting are tolerated, code fences (```bash) are not names
var aiNameRegex = regexp.MustCompile("(?m)^[ \t]*(?:(?:[-*•]|[0-9]+[.)])[ \t]+)?[`*]{0,2}([a-zA-Z0-9@_+][a-zA-Z0-9@._+-]*)[`*]*[ \t\r]*$")

// asks the configured AI for packages and returns their names, best match first
func askAi(conf *config.Settings, shell, text string) ([]string, error) {
	prompt, err := config.AiPrompt()
	if err != nil {
		return nil, err
	}

	var answer string
	if conf.AiProvider == "Claude API" {
		answer, err = askClaude(UrlClaudeApi, os.Getenv("ANTHROPIC_API_KEY"), conf.AiModel, prompt, text, aiTimeout)
	} else {
		answer, err = runAiCommand(shell, conf.AiCommand, prompt+"\n\nRequest:\n"+text, aiTimeout)
	}
	if err != nil {
		return nil, err
	}

	return parsePackageNames(answer), nil
}

// runs a command that reads our request from stdin and prints the answer
func runAiCommand(shell, command, input string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, shell, "-c", command)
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

// calls the Claude API and returns the answer
func askClaude(apiUrl, apiKey, model, prompt, text string, timeout time.Duration) (string, error) {
	if apiKey == "" {
		return "", errors.New("Claude API: environment variable ANTHROPIC_API_KEY is not set")
	}
	client := http.Client{
		Timeout: timeout,
	}

	data, err := json.Marshal(map[string]any{
		"model":      model,
		"max_tokens": 16000,
		"system":     prompt,
		"messages":   []map[string]string{{"role": "user", "content": text}},
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", apiUrl, bytes.NewReader(data))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "pacseek/"+version)
	req.Header.Set("anthropic-version", "2026-10-21")
	req.Header.Set("x-api-key", apiKey)

	r, err := client.Do(req)
	if err != nil {
		return "", err
	}

	defer r.Body.Close()

	var a struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Error      struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	err = json.NewDecoder(r.Body).Decode(&a)
	if a.Error.Message != "" {
		return "", errors.New("Claude API: " + a.Error.Message)
	}
	if r.StatusCode != http.StatusOK {
		return "", errors.New("Claude API: " + r.Status)
	}
	if err != nil {
		return "", err
	}
	if a.StopReason == "refusal" {
		return "", errors.New("Claude API: the request was declined, try to describe it differently")
	}

	answer := ""
	for _, c := range a.Content {
		answer += c.Text
	}

	return answer, nil
}

// extracts the package names from an AI answer
func parsePackageNames(answer string) []string {
	names := []string{}
	for _, match := range aiNameRegex.FindAllStringSubmatch(answer, -1) {
		if !util.SliceContains(names, match[1]) {
			names = append(names, match[1])
		}
	}

	return names
}

// returns the packages that exist, in the order of "names"
func rankPackages(names []string, infos []InfoRecord, max int) []Package {
	packages := []Package{}
	for _, name := range names {
		var best *InfoRecord
		installed := false
		for i, info := range infos {
			if info.Name != name {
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

	return packages
}
