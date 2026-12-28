package pacseek

import (
	"encoding/json"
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
		{"code block with language", "```bash\nkdenlive\n```", []string{"kdenlive"}},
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

	// child process that keeps running after the answer
	out, err = runAiCommand("/bin/sh", "sleep 20 & echo kdenlive", "", 10*time.Second)
	assert.Nil(t, err)
	assert.Equal(t, "kdenlive\n", out)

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

// starts pacseek on a simulated screen. The AUR knows a single package: "aur-tool"
func (suite *pacseekTestSuite) startUI(conf *config.Settings, flags args.Flags) (*UI, tcell.SimulationScreen) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[{"Name":"aur-tool","PackageBase":"aur-tool"}]}`))
	}))
	suite.T().Cleanup(srv.Close)
	conf.AurRpcUrl = srv.URL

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
	conf.AiCommand = "cat > " + started + "; sleep 1; printf 'pacman\\ninvented\\naur-tool\\nglibc\\n'"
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

	// packages are shown in the order of the AI and the first one is selected
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	suite.Equal([]string{"pacman", "aur-tool", "glibc"}, ps.listedPackages())
	ps.app.QueueUpdate(func() { suite.Equal("pacman", ps.selectedPackage.Name) })
	b, _ := os.ReadFile(started)
	suite.True(strings.HasSuffix(string(b), "Manage My Packages"), "description has been changed")

	// second search comes from the cache
	suite.Nil(os.Remove(started))
	ps.app.QueueUpdate(func() { ps.search("Manage My Packages") })
	suite.Equal([]string{"pacman", "aur-tool", "glibc"}, ps.listedPackages())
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
		conf.AiCommand = command
		ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "edit videos", AiSearch: true})

		suite.Eventually(func() bool { return strings.Contains(ps.shownMessage(), exp) }, 5*time.Second, 20*time.Millisecond, command)
		suite.Empty(ps.listedPackages())
	}
}

func (suite *pacseekTestSuite) TestAiSearchDisabledAur() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiCommand = "echo aur-tool; echo glibc"
	conf.DisableAur = true
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "c library", AiSearch: true})

	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	suite.Equal([]string{"glibc"}, ps.listedPackages())
}

func (suite *pacseekTestSuite) TestSaveAiSettings() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	ps, _ := suite.startUI(config.Defaults(), args.Flags{})

	ps.app.QueueUpdate(func() {
		ps.formSettings.GetFormItemByLabel("AI provider: ").(*tview.DropDown).SetCurrentOption(1)
		ps.formSettings.GetFormItemByLabel("AI command: ").(*tview.InputField).SetText("gemini -p ''")
		ps.formSettings.GetFormItemByLabel("Claude API model: ").(*tview.InputField).SetText("claude-haiku-5-5")
		suite.True(ps.settingsChanged)
		ps.saveSettings(false)
	})

	conf, err := config.Load()
	suite.Nil(err, err)
	suite.Equal("Claude API", conf.AiProvider)
	suite.Equal("gemini -p ''", conf.AiCommand)
	suite.Equal("claude-haiku-5-5", conf.AiModel)
}

func (suite *pacseekTestSuite) TestAiSearchReplacedBySearch() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiCommand = "sleep 2; echo pacman"
	conf.DisableAur = true
	conf.SearchMode = "StartsWith"
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "manage packages", AiSearch: true})

	// other searches don't wait for the AI
	ps.app.QueueUpdate(func() {
		ps.toggleAiSearch()
		ps.search("glibc")
	})
	suite.Eventually(func() bool { return util.SliceContains(ps.listedPackages(), "glibc") }, 1500*time.Millisecond, 20*time.Millisecond)

	// the late answer doesn't replace them
	time.Sleep(2500 * time.Millisecond)
	suite.Contains(ps.listedPackages(), "glibc")
	ps.app.QueueUpdate(func() { suite.Equal("glibc", ps.selectedPackage.Name) })
}

func (suite *pacseekTestSuite) TestAiSearchAfterEmptySearch() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiCommand = "sleep 1; echo pacman"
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
	conf.AiCommand = "sleep 2; echo pacman"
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
	conf.AiCommand = "echo pacman; echo glibc"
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
		ps.updateInstalledState()

		ps.sortAndRedrawPackageList('N')
		suite.Equal(true, ps.tablePackages.GetCell(1, 2).Reference)

		// the cached list is still in the order of the AI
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
	conf.AiCommand = "sleep 1; echo pacman"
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
