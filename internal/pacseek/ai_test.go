package pacseek

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/moson-mo/pacseek/internal/config"
	"github.com/stretchr/testify/assert"
)

func TestParsePackageNames(t *testing.T) {
	cases := []struct {
		name   string
		answer string
		names  []string
	}{
		{"one per line", "kdenlive\nlosslesscut-bin\n", []string{"kdenlive", "losslesscut-bin"}},
		{"numbered", "1. kdenlive\n2) 7zip\n", []string{"kdenlive", "7zip"}},
		{"bullets and backticks", "- `gtk+`\n* **r**\n", []string{"gtk+", "r"}},
		{"windows line ends and blank lines", "\r\nkdenlive\r\n\r\nshotcut\r\n", []string{"kdenlive", "shotcut"}},
		{"prose", "Here are some packages:\n\nkdenlive\n\nHope this helps!", []string{"kdenlive"}},
		{"code block", "```\nkdenlive\n```", []string{"kdenlive"}},
		{"duplicates", "kdenlive\nshotcut\nkdenlive", []string{"kdenlive", "shotcut"}},
		{"not a package name", "-rf\n$(reboot)\nfoo;bar", []string{}},
		{"empty", "", []string{}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.names, parsePackageNames(c.answer))
		})
	}
}

func TestRankPackages(t *testing.T) {
	infos := []InfoRecord{
		{Name: "aur-only", Source: "AUR", NumVotes: 5},
		{Name: "both", Source: "AUR"},
		{Name: "both", Source: "extra"},
		{Name: "aur-installed", Source: "AUR", LocalVersion: ""},
		{Name: "aur-installed", Source: "local", LocalVersion: "1"},
		{Name: "gone", Source: "local", LocalVersion: "1"},
	}

	p := rankPackages([]string{"both", "invented", "aur-installed", "gone", "aur-only"}, infos, 10)
	assert.Len(t, p, 4)
	assert.Equal(t, "both", p[0].Name)
	assert.Equal(t, "extra", p[0].Source)
	assert.False(t, p[0].IsInstalled)
	assert.Equal(t, "aur-installed", p[1].Name)
	assert.Equal(t, "AUR", p[1].Source)
	assert.True(t, p[1].IsInstalled)
	assert.Equal(t, "local", p[2].Source)
	assert.Equal(t, "aur-only", p[3].Name)
	assert.Equal(t, 5, p[3].Votes)

	assert.Len(t, rankPackages([]string{"both", "aur-only"}, infos, 1), 1)
	assert.Empty(t, rankPackages([]string{"invented"}, infos, 10))
}

func TestRunAiCommand(t *testing.T) {
	// input is passed on as is
	input := `edit "videos"; $(echo hacked) ` + "`id`"
	out, err := runAiCommand("/bin/sh", "cat", input, time.Second)
	assert.Nil(t, err)
	assert.Equal(t, input, out)

	// errors
	_, err = runAiCommand("/bin/sh", "echo not logged in >&2; exit 1", "", time.Second)
	assert.ErrorContains(t, err, "not logged in")
	_, err = runAiCommand("/bin/sh", "echo limit reached; exit 1", "", time.Second)
	assert.ErrorContains(t, err, "limit reached")
	_, err = runAiCommand("/bin/sh", "nonsense_nonsense", "", time.Second)
	assert.ErrorContains(t, err, "nonsense_nonsense")

	// timeout, with a child process that keeps running
	start := time.Now()
	_, err = runAiCommand("/bin/sh", "sleep 20; true", "", 100*time.Millisecond)
	assert.ErrorContains(t, err, "no answer")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestAskClaude(t *testing.T) {
	status := http.StatusOK
	response := `{"content":[{"type":"thinking","thinking":""},{"type":"text","text":"kdenlive\nshotcut"}],"stop_reason":"end_turn"}`
	var header http.Header
	var body map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		header = r.Header
		json.Unmarshal(b, &body)
		w.WriteHeader(status)
		w.Write([]byte(response))
	}))
	defer srv.Close()

	// ok
	a, err := askClaude(srv.URL, "key", "claude-opus-5-6", "prompt", `edit "videos"`, time.Second)
	assert.Nil(t, err)
	assert.Equal(t, "kdenlive\nshotcut", a)
	assert.Equal(t, "key", header.Get("x-api-key"))
	assert.Equal(t, "2026-10-21", header.Get("anthropic-version"))
	assert.Equal(t, "claude-opus-5-6", body["model"])
	assert.Equal(t, "prompt", body["system"])
	assert.Equal(t, []any{map[string]any{"role": "user", "content": `edit "videos"`}}, body["messages"])

	// nok
	response = `{"content":[],"stop_reason":"refusal"}`
	_, err = askClaude(srv.URL, "key", "claude-opus-5-6", "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "declined")

	status = http.StatusUnauthorized
	response = `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`
	_, err = askClaude(srv.URL, "key", "claude-opus-5-6", "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "invalid x-api-key")

	status = http.StatusBadGateway
	response = `<html>`
	_, err = askClaude(srv.URL, "key", "claude-opus-5-6", "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "502")

	_, err = askClaude("nonsense", "key", "claude-opus-5-6", "prompt", "text", time.Second)
	assert.NotNil(t, err)

	_, err = askClaude(srv.URL, "", "claude-opus-5-6", "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "ANTHROPIC_API_KEY")
}

func TestAskAi(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "")
	conf := config.Defaults()

	// the command gets our prompt and the description
	conf.AiCommand = `grep -q "edit videos" && echo kdenlive`
	names, err := askAi(conf, "/bin/sh", "edit videos")
	assert.Nil(t, err)
	assert.Equal(t, []string{"kdenlive"}, names)

	// the other provider doesn't run the command
	conf.AiProvider = "Claude API"
	_, err = askAi(conf, "/bin/sh", "edit videos")
	assert.ErrorContains(t, err, "ANTHROPIC_API_KEY")
}
