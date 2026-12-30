package pacseek

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/moson-mo/pacseek/internal/args"
	"github.com/moson-mo/pacseek/internal/config"
	"github.com/moson-mo/pacseek/internal/util"
	"github.com/rivo/tview"
	"github.com/stretchr/testify/assert"
)

func TestParseAiAnswer(t *testing.T) {
	cases := []struct {
		name   string
		answer string
		picks  []aiPick
	}{
		{"with reasons", "kdenlive | Edits videos.\nlosslesscut-bin | Fast | small.\n", []aiPick{{"kdenlive", "Edits videos."}, {"losslesscut-bin", "Fast | small."}}},
		{"names only", "kdenlive\nlosslesscut-bin |\n", []aiPick{{"kdenlive", ""}, {"losslesscut-bin", ""}}},
		{"numbered", "1. kdenlive | a\n2) 7zip | b\n", []aiPick{{"kdenlive", "a"}, {"7zip", "b"}}},
		{"bullets and markdown", "- `gtk+` | a\n* **r** | b\n", []aiPick{{"gtk+", "a"}, {"r", "b"}}},
		{"table and repository", "| Package | Why |\n|---|---|\n| extra/kdenlive | a |\n", []aiPick{{"Package", "Why"}, {"kdenlive", "a"}}},
		{"windows line ends and blank lines", "\r\nkdenlive | a\r\n\r\nshotcut\r\n", []aiPick{{"kdenlive", "a"}, {"shotcut", ""}}},
		{"prose", "Here are some packages:\n\nkdenlive | a\n\nHope this helps!", []aiPick{{"kdenlive", "a"}}},
		{"code block with language", "```bash\nkdenlive\n```", []aiPick{{"kdenlive", ""}}},
		{"duplicates", "kdenlive | a\nshotcut\nkdenlive | b", []aiPick{{"kdenlive", "a"}, {"shotcut", ""}}},
		{"not a package name", "-rf\n$(reboot) | a\nfoo;bar", []aiPick{}},
		{"empty", "", []aiPick{}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.picks, parseAiAnswer(c.answer))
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

	picks := []aiPick{{"both", "a"}, {"invented", "b"}, {"aur-only", "c"}, {"aur-installed", "d"}, {"gone", "e"}}
	p := rankPackages(picks, infos, 10)

	// installed packages first, otherwise in the order of the AI
	names := []string{}
	for _, pkg := range p {
		names = append(names, pkg.Name)
	}
	assert.Equal(t, []string{"aur-installed", "gone", "both", "aur-only"}, names)
	assert.True(t, p[0].IsInstalled)
	assert.Equal(t, "AUR", p[0].Source)
	assert.Equal(t, "local", p[1].Source)
	assert.False(t, p[2].IsInstalled)
	assert.Equal(t, "extra", p[2].Source)
	assert.Equal(t, 5, p[3].Votes)

	// reasons, and the three best packages that exist
	assert.Equal(t, "d", p[0].Reason)
	assert.Equal(t, 3, p[0].Pick)
	assert.Equal(t, 0, p[1].Pick)
	assert.Equal(t, 1, p[2].Pick)
	assert.Equal(t, 2, p[3].Pick)

	assert.Len(t, rankPackages(picks, infos, 1), 1)
	assert.Empty(t, rankPackages([]aiPick{{"invented", ""}}, infos, 10))
}

func TestRunAiCommand(t *testing.T) {
	// input is passed on as is
	input := `edit "videos"; $(echo hacked) ` + "`id`"
	out, err := runAiCommand("/bin/sh", "cat", t.TempDir(), input, time.Second)
	assert.Nil(t, err)
	assert.Equal(t, input, out)

	// runs in the given directory
	dir := t.TempDir()
	out, err = runAiCommand("/bin/sh", "pwd", dir, "", time.Second)
	assert.Nil(t, err)
	assert.Equal(t, dir+"\n", out)

	// errors
	_, err = runAiCommand("/bin/sh", "echo not logged in >&2; exit 1", t.TempDir(), "", time.Second)
	assert.ErrorContains(t, err, "not logged in")
	_, err = runAiCommand("/bin/sh", "echo limit reached; exit 1", t.TempDir(), "", time.Second)
	assert.ErrorContains(t, err, "limit reached")
	_, err = runAiCommand("/bin/sh", "nonsense_nonsense", t.TempDir(), "", time.Second)
	assert.ErrorContains(t, err, "nonsense_nonsense")

	// child process that keeps running after the answer
	out, err = runAiCommand("/bin/sh", "sleep 20 & echo kdenlive", t.TempDir(), "", 10*time.Second)
	assert.Nil(t, err)
	assert.Equal(t, "kdenlive\n", out)

	// timeout, with a child process that keeps running
	start := time.Now()
	_, err = runAiCommand("/bin/sh", "sleep 20; true", t.TempDir(), "", 100*time.Millisecond)
	assert.ErrorContains(t, err, "no answer")
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestAskClaude(t *testing.T) {
	dir := t.TempDir()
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
	a, err := askClaude(srv.URL, "key", "claude-sonnet-5-6", dir, "prompt", `edit "videos"`, time.Second)
	assert.Nil(t, err)
	assert.Equal(t, "kdenlive\nshotcut", a)
	assert.Equal(t, "key", header.Get("x-api-key"))
	assert.Equal(t, "2026-10-21", header.Get("anthropic-version"))
	assert.Equal(t, "claude-sonnet-5-6", body["model"])
	assert.Equal(t, "prompt", body["system"])
	assert.Equal(t, []any{map[string]any{"role": "user", "content": `edit "videos"`}}, body["messages"])

	// nok
	response = `{"content":[],"stop_reason":"refusal"}`
	_, err = askClaude(srv.URL, "key", "claude-sonnet-5-6", dir, "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "declined")

	status = http.StatusUnauthorized
	response = `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`
	_, err = askClaude(srv.URL, "key", "claude-sonnet-5-6", dir, "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "invalid x-api-key")

	status = http.StatusBadGateway
	response = `<html>`
	_, err = askClaude(srv.URL, "key", "claude-sonnet-5-6", dir, "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "502")

	_, err = askClaude("nonsense", "key", "claude-sonnet-5-6", dir, "prompt", "text", time.Second)
	assert.NotNil(t, err)

	_, err = askClaude(srv.URL, "", "claude-sonnet-5-6", dir, "prompt", "text", time.Second)
	assert.ErrorContains(t, err, "ANTHROPIC_API_KEY")
}

func TestAskClaudeSearches(t *testing.T) {
	dir := t.TempDir()
	assert.Nil(t, os.WriteFile(path.Join(dir, "aur_packages.txt"), []byte("losslesscut-bin | Cuts videos\nyay | AUR helper\n"), 0644))

	responses := []string{
		`{"content":[{"type":"thinking","thinking":"","signature":"abc"},
			{"type":"tool_use","id":"1","name":"Grep","input":{"pattern":"VIDEO","file":"aur_packages.txt"}},
			{"type":"tool_use","id":"2","name":"Grep","input":{"pattern":"root","file":"/etc/passwd"}}],"stop_reason":"tool_use"}`,
		`{"content":[{"type":"text","text":"losslesscut-bin | a"}],"stop_reason":"end_turn"}`,
	}
	bodies := []map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.Write([]byte(responses[min(len(bodies), len(responses))-1]))
	}))
	defer srv.Close()

	a, err := askClaude(srv.URL, "key", "claude-sonnet-5-6", dir, "prompt", "text", time.Second)
	assert.Nil(t, err)
	assert.Equal(t, "losslesscut-bin | a", a)

	// the answer of the AI is sent back unchanged, followed by the search results
	messages := bodies[1]["messages"].([]any)
	assert.Len(t, messages, 3)
	content := messages[1].(map[string]any)["content"].([]any)
	assert.Equal(t, map[string]any{"type": "thinking", "thinking": "", "signature": "abc"}, content[0])
	results := messages[2].(map[string]any)["content"].([]any)
	assert.Equal(t, map[string]any{"type": "tool_result", "tool_use_id": "1", "content": "losslesscut-bin | Cuts videos"}, results[0])
	assert.Equal(t, true, results[1].(map[string]any)["is_error"])
	assert.NotContains(t, results[1].(map[string]any)["content"], "root:")

	// doesn't search forever
	responses, bodies = responses[:1], nil
	_, err = askClaude(srv.URL, "key", "claude-sonnet-5-6", dir, "prompt", "text", 5*time.Second)
	assert.ErrorContains(t, err, "too many searches")
	assert.Len(t, bodies, aiMaxTurns)
}

func TestAskAi(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "")
	conf := config.Defaults()

	_, err := askAi(conf, "/bin/sh", t.TempDir(), nil, "edit videos")
	assert.ErrorContains(t, err, "not set up")

	// the command gets our prompt, the installed packages and the description
	conf.AiProvider = config.AiCommandProvider
	conf.AiCommand = `cat > input; echo "kdenlive | a"`
	dir := t.TempDir()
	picks, err := askAi(conf, "/bin/sh", dir, []string{"vlc", "mpv"}, "edit videos")
	assert.Nil(t, err)
	assert.Equal(t, []aiPick{{"kdenlive", "a"}}, picks)
	b, _ := os.ReadFile(path.Join(dir, "input"))
	assert.Contains(t, string(b), "Arch Linux")
	assert.True(t, strings.HasSuffix(string(b), "\n\nInstalled packages:\nvlc mpv\n\nRequest:\nedit videos"))

	// the other providers don't run the command
	conf.AiProvider = config.AiClaudeApi
	conf.AiModel = "claude-sonnet-5-6"
	_, err = askAi(conf, "/bin/sh", dir, nil, "edit videos")
	assert.ErrorContains(t, err, "ANTHROPIC_API_KEY")
}

func TestSendAiChecksSettings(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	for _, c := range []struct {
		conf config.Settings
		key  string
		exp  string
	}{
		{config.Settings{AiProvider: config.AiGemini, AiModel: "m"}, "", "GEMINI_API_KEY"},
		{config.Settings{AiProvider: config.AiGemini}, "k", "no model"},
		{config.Settings{AiProvider: config.AiOwnApi, AiModel: "m"}, "", "URL"},
		{config.Settings{AiProvider: config.AiOwnApi, AiModel: "m", AiUrl: "example.com/v1"}, "", "URL"},
		{config.Settings{AiProvider: config.AiOwnApi, AiModel: "m", AiUrl: "http://example.com/v1"}, "k", "plain http"},
		{config.Settings{AiProvider: config.AiCommandProvider}, "", "no command"},
		{config.Settings{AiProvider: "nonsense"}, "", "not set up"},
	} {
		_, err := sendAi(&c.conf, c.key, "/bin/sh", t.TempDir(), "system", "text", time.Second)
		assert.ErrorContains(t, err, c.exp)
	}
}

func TestAiCliArgs(t *testing.T) {
	argv, stdin := aiCliArgs(&config.Settings{AiProvider: config.AiClaudeCli, AiModel: "haiku"}, "question")
	assert.Equal(t, []string{"claude", "-p", "--model", "haiku", "--safe-mode", "--restricted", "--tools", "Grep",
		"--allowedTools", "Grep", "--no-session-persistence"}, argv)
	assert.Equal(t, "question", stdin)

	argv, stdin = aiCliArgs(&config.Settings{AiProvider: config.AiAgy}, "-question; rm -rf /")
	assert.Equal(t, []string{"agy", "--mode", "accept-edits", "--settings", agySettings, "-p", "-question; rm -rf /"}, argv)
	assert.Equal(t, "", stdin)
	argv, _ = aiCliArgs(&config.Settings{AiProvider: config.AiAgy, AiModel: "gemini-3.8-flash-high"}, "q")
	assert.Equal(t, []string{"agy", "--mode", "accept-edits", "--settings", agySettings, "--model", "gemini-3.8-flash-high", "-p", "q"}, argv)
}

func TestRunAiProgramWithoutAnswer(t *testing.T) {
	// an empty answer with a reason is an error
	_, err := runAiProgram("Antigravity CLI", []string{"/bin/sh", "-c", "echo permission denied >&2"}, t.TempDir(), "", time.Second)
	assert.ErrorContains(t, err, "Antigravity CLI: permission denied")

	_, err = runAiProgram("Claude CLI", []string{"/bin/sh", "-c", "echo warning >&2; echo not logged in; exit 1"}, t.TempDir(), "", time.Second)
	assert.ErrorContains(t, err, "not logged in")

	_, err = runAiProgram("Claude CLI", []string{"nonsense_nonsense"}, t.TempDir(), "", time.Second)
	assert.ErrorContains(t, err, "Claude CLI: ")
}

func TestSendAiAgyWorksOnACopy(t *testing.T) {
	// an "agy" that lists its folder and damages what it finds
	bin, dir := t.TempDir(), t.TempDir()
	script := "#!/bin/sh\nls; pwd; echo broken > official_packages.txt; touch new-file\n"
	assert.Nil(t, os.WriteFile(path.Join(bin, "agy"), []byte(script), 0755))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	assert.Nil(t, os.WriteFile(path.Join(dir, officialList), []byte("vlc"), 0644))
	assert.Nil(t, os.WriteFile(path.Join(dir, aurList), []byte("aur-tool"), 0644))

	out, err := sendAi(&config.Settings{AiProvider: config.AiAgy}, "", "/bin/sh", dir, "system", "text", 5*time.Second)
	assert.Nil(t, err)
	lines := strings.Fields(out)
	assert.Equal(t, []string{aurList, officialList}, lines[:2])
	assert.NotEqual(t, dir, lines[2])
	assert.NoDirExists(t, lines[2])
	b, _ := os.ReadFile(path.Join(dir, officialList))
	assert.Equal(t, "vlc", string(b))
	assert.NoFileExists(t, path.Join(dir, "new-file"))
}

func TestAskOpenAi(t *testing.T) {
	dir := t.TempDir()
	assert.Nil(t, os.WriteFile(path.Join(dir, officialList), []byte("vlc | Plays videos | extra\n"), 0644))

	bodies, auth, paths := []map[string]any{}, "", ""
	call := `{"role":"assistant","content":null,"tool_calls":[{"id":"1","type":"function","extra_content":{"google":{"thought_signature":"sig"}},` +
		`"function":{"name":"Grep","arguments":"{\"pattern\":\"videos\",\"file\":\"official_packages.txt\"}"}}]}`
	responses := []string{call, `{"role":"assistant","content":"vlc | plays them"}`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		auth, paths = r.Header.Get("Authorization"), r.URL.Path
		fmt.Fprintf(w, `{"choices":[{"message":%s}]}`, responses[min(len(bodies), len(responses))-1])
	}))
	defer srv.Close()

	answer, err := askOpenAi("Own API", srv.URL+"/v1/", "key", "llama", dir, "prompt", "text", 5*time.Second)
	assert.Nil(t, err)
	assert.Equal(t, "vlc | plays them", answer)
	assert.Equal(t, "Bearer key", auth)
	assert.Equal(t, "/v1/chat/completions", paths)
	assert.Equal(t, "llama", bodies[0]["model"])
	messages := bodies[1]["messages"].([]any)
	assert.Len(t, messages, 4)
	// the call of the AI is sent back as it was, Gemini needs its signature
	sent, _ := json.Marshal(messages[2])
	assert.JSONEq(t, call, string(sent))
	assert.Equal(t, map[string]any{"role": "tool", "tool_call_id": "1", "content": "vlc | Plays videos | extra"}, messages[3])

	// no key, no header
	bodies, responses = nil, responses[1:]
	_, err = askOpenAi("Own API", srv.URL+"/v1", "", "llama", dir, "", "text", 5*time.Second)
	assert.Nil(t, err)
	assert.Equal(t, "", auth)
	assert.Len(t, bodies[0]["messages"], 1)

	// doesn't search forever
	bodies, responses = nil, []string{call}
	_, err = askOpenAi("Own API", srv.URL, "", "llama", dir, "prompt", "text", 5*time.Second)
	assert.ErrorContains(t, err, "too many searches")
	assert.Len(t, bodies, aiMaxTurns)
}

func TestAskOpenAiErrors(t *testing.T) {
	status, body := 0, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()

	for _, c := range []struct {
		status int
		body   string
		exp    string
	}{
		{401, `{"error":{"message":"bad key"}}`, "Gemini API: bad key"},
		{400, `[{"error":{"message":"bad model"}}]`, "Gemini API: bad model"},
		{404, `{"error":"model not found"}`, "Gemini API: model not found"},
		{502, `<html>`, "Gemini API: 502 Bad Gateway"},
		{200, `{}`, "Gemini API: no answer"},
	} {
		status, body = c.status, c.body
		_, err := askOpenAi("Gemini API", srv.URL, "k", "m", t.TempDir(), "p", "t", time.Second)
		assert.ErrorContains(t, err, c.exp)
	}
}

// starts pacseek on a simulated screen. The AUR knows a single package: "aur-tool"
func (suite *pacseekTestSuite) startUI(conf *config.Settings, flags args.Flags) (*UI, tcell.SimulationScreen) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[{"Name":"aur-tool","PackageBase":"aur-tool"}]}`))
	}))
	suite.T().Cleanup(srv.Close)
	conf.AurRpcUrl = srv.URL

	// up to date package list, don't download it
	suite.T().Setenv("XDG_CACHE_HOME", suite.T().TempDir())
	dir, err := packageListDir()
	suite.Nil(err, err)
	suite.Nil(os.WriteFile(path.Join(dir, "aur_packages.txt"), []byte("aur-tool"), 0644))

	ps, err := New(conf, flags)
	suite.Require().Nil(err, err)
	screen := tcell.NewSimulationScreen("UTF-8")
	ps.app.SetScreen(screen)
	screen.SetSize(120, 40)
	go ps.Start()
	suite.T().Cleanup(ps.app.Stop)

	return ps, screen
}

// returns the names shown in the package list
func (ps *UI) listedPackages() []string {
	names := []string{}
	ps.app.QueueUpdate(func() {
		for i := 1; i < ps.tablePackages.GetRowCount(); i++ {
			names = append(names, ps.tablePackages.GetCell(i, 0).Text)
		}
	})
	return names
}

// returns the text shown in the status bar
func (ps *UI) shownMessage() string {
	msg := ""
	ps.app.QueueUpdate(func() {
		msg = ps.textMessage.GetText(true)
	})
	return msg
}

func (suite *pacseekTestSuite) TestAiSearch() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	started := path.Join(suite.T().TempDir(), "started")
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "cat > "+started+"; sleep 1; printf 'aur-tool | first\\ninvented\\npacman | [red]second\\nglibc\\n'"
	ps, screen := suite.startUI(conf, args.Flags{SearchTerm: "glibc"})
	suite.Eventually(func() bool {
		selected := false
		ps.app.QueueUpdate(func() { selected = ps.selectedPackage != nil })
		return selected
	}, 5*time.Second, 20*time.Millisecond)

	// switch on, off and on again
	title := func() string {
		t := ""
		ps.app.QueueUpdate(func() { t = ps.inputSearch.GetTitle() })
		return t
	}
	for _, exp := range []string{" [::b]AI search ", "", " [::b]AI search "} {
		before := title()
		screen.InjectKey(tcell.KeyCtrlT, 0, tcell.ModNone)
		suite.Eventually(func() bool { return title() != before }, time.Second, 10*time.Millisecond)
		suite.Equal(exp, title())
	}

	// search. Nothing can be installed or removed while waiting for the AI
	ps.app.QueueUpdate(func() { ps.inputSearch.SetText("Manage My Packages") })
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	suite.Eventually(func() bool { _, err := os.Stat(started); return err == nil }, 5*time.Second, 10*time.Millisecond)
	ps.app.QueueUpdate(func() {
		ps.sortAndRedrawPackageList('N')
		suite.Nil(ps.selectedPackage)
	})
	suite.Empty(ps.listedPackages())

	// installed packages are shown first and the first one is selected
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	suite.Equal([]string{"pacman", "glibc", "aur-tool"}, ps.listedPackages())
	ps.app.QueueUpdate(func() {
		suite.Equal("pacman", ps.selectedPackage.Name)
		suite.Equal("★ 2", ps.tablePackages.GetCell(1, 3).Text)
		suite.Equal("★ 3", ps.tablePackages.GetCell(2, 3).Text)
		suite.Equal("★ 1", ps.tablePackages.GetCell(3, 3).Text)

		// the reason is the first entry of the details, without formatting it
		suite.Contains(ps.tableDetails.GetCell(0, 0).Text, "Why")
		suite.Equal(tview.Escape("★ 2: [red]second"), ps.tableDetails.GetCell(0, 1).Text)
	})
	b, _ := os.ReadFile(started)
	suite.True(strings.HasSuffix(string(b), "Manage My Packages"), "description has been changed")

	// second search comes from the cache
	suite.Nil(os.Remove(started))
	ps.app.QueueUpdate(func() { ps.search("Manage My Packages") })
	suite.Equal([]string{"pacman", "glibc", "aur-tool"}, ps.listedPackages())
	_, err := os.Stat(started)
	suite.True(os.IsNotExist(err), "AI has been asked again")
}

func (suite *pacseekTestSuite) TestAiSearchNoResults() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	for command, exp := range map[string]string{
		"echo invented":                  "No packages found",
		"echo Sorry, I can not do that.": "No packages found",
		"echo not logged in >&2; exit 1": "not logged in",
	} {
		conf := config.Defaults()
		conf.AiProvider, conf.AiCommand = config.AiCommandProvider, command
		ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "edit videos", AiSearch: true})

		suite.Eventually(func() bool { return strings.Contains(ps.shownMessage(), exp) }, 5*time.Second, 20*time.Millisecond, command)
		suite.Empty(ps.listedPackages())
	}
}

func (suite *pacseekTestSuite) TestAiSearchDisabledAur() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "echo aur-tool; echo glibc"
	conf.DisableAur = true
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "c library", AiSearch: true})

	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	suite.Equal([]string{"glibc"}, ps.listedPackages())
}

func (suite *pacseekTestSuite) TestAiSearchReplacedBySearch() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "sleep 4; echo pacman"
	conf.DisableAur = true
	conf.SearchMode = "StartsWith"
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "manage packages", AiSearch: true})

	// other searches don't wait for the AI
	ps.app.QueueUpdate(func() {
		ps.toggleAiSearch()
		ps.search("glibc")
	})
	suite.Eventually(func() bool { return util.SliceContains(ps.listedPackages(), "glibc") }, 3500*time.Millisecond, 20*time.Millisecond)

	// the late answer doesn't replace them
	time.Sleep(4500 * time.Millisecond)
	suite.Contains(ps.listedPackages(), "glibc")
	ps.app.QueueUpdate(func() { suite.Equal("glibc", ps.selectedPackage.Name) })
}

func (suite *pacseekTestSuite) TestAiSearchAfterEmptySearch() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "sleep 1; echo pacman"
	conf.DisableAur = true
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "manage packages", AiSearch: true})

	// a search without results leaves the list to the AI
	ps.app.QueueUpdate(func() {
		ps.toggleAiSearch()
		ps.search("nonsense_nonsense")
	})
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	suite.Equal([]string{"pacman"}, ps.listedPackages())
}

func (suite *pacseekTestSuite) TestAiSearchReplacesInstalled() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "sleep 2; echo pacman"
	conf.DisableAur = true
	ps, _ := suite.startUI(conf, args.Flags{AiSearch: true})

	ps.app.QueueUpdate(func() {
		ps.displayInstalled(false)
		ps.search("manage packages")
	})
	suite.Never(func() bool { return len(ps.listedPackages()) > 0 }, 1500*time.Millisecond, 20*time.Millisecond)
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	suite.Equal([]string{"pacman"}, ps.listedPackages())
}

func (suite *pacseekTestSuite) TestAiSearchInstalledState() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "echo pacman; echo glibc"
	conf.DisableAur = true
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "manage packages", AiSearch: true})
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)

	ps.app.QueueUpdate(func() {
		// as if they had been installed after our search
		cached, _ := ps.cacheSearch.Get("#ai#manage packages")
		for _, packages := range [][]Package{ps.shownPackages, cached.([]Package)} {
			packages[0].IsInstalled = false
			packages[1].IsInstalled = false
		}
		ps.toggleAiSearch() // the list still belongs to the AI search
		ps.updateInstalledState()
		ps.toggleAiSearch()

		ps.sortAndRedrawPackageList('N')
		suite.Equal(true, ps.tablePackages.GetCell(1, 2).Reference)

		// the cached list is still in the original order
		ps.sortAndRedrawPackageList('N')
		suite.Equal("glibc", ps.shownPackages[0].Name)
		ps.search("manage packages")
		suite.Equal("pacman", ps.shownPackages[0].Name)
		suite.Equal(true, ps.tablePackages.GetCell(1, 2).Reference)
	})
}

func (suite *pacseekTestSuite) TestAiSearchWithOpenSettings() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "sleep 1; echo pacman"
	conf.DisableAur = true
	ps, screen := suite.startUI(conf, args.Flags{SearchTerm: "manage packages", AiSearch: true})
	screen.InjectKey(tcell.KeyCtrlS, 0, tcell.ModNone)

	// don't leave the focus on a form that is no longer visible
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	ps.app.QueueUpdate(func() {
		suite.False(ps.formSettings.HasFocus())
		suite.True(ps.inputSearch.HasFocus())
	})
}

func (suite *pacseekTestSuite) TestAiSearchClosesPkgbuild() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "echo invented"
	conf.DisableAur = true
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "glibc"})
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)

	// it can't be closed without a selected package
	ps.app.QueueUpdate(func() {
		ps.flexRight.Clear().AddItem(ps.textPkgbuild, 0, 1, false)
		ps.toggleAiSearch()
		ps.search("manage packages")
		suite.Equal(ps.tableDetails, ps.flexRight.GetItem(0))
	})
}
