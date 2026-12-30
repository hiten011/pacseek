package pacseek

import (
	"os"
	"path"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/moson-mo/pacseek/internal/args"
	"github.com/moson-mo/pacseek/internal/config"
	"github.com/moson-mo/pacseek/internal/util"
	"github.com/rivo/tview"
)

// runs a check inside the event loop until it is true
func (suite *pacseekTestSuite) waitFor(ps *UI, what string, check func() bool) {
	suite.T().Helper()
	suite.Require().Eventually(func() bool {
		ok := false
		ps.app.QueueUpdate(func() { ok = check() })
		return ok
	}, 5*time.Second, 20*time.Millisecond, what)
}

func press(screen tcell.SimulationScreen, keys ...tcell.Key) {
	for _, key := range keys {
		screen.InjectKey(key, 0, tcell.ModNone)
	}
}

func (ps *UI) inAiList() bool { return ps.aiSetupList != nil && ps.aiSetupList.HasFocus() }
func (ps *UI) inAiForm() bool { return ps.aiSetupForm != nil && ps.aiSetupForm.HasFocus() }
func (ps *UI) aiResult() string {
	if ps.aiSetupResult == nil {
		return ""
	}
	return ps.aiSetupResult.GetText(true)
}

// opens the form of a provider from the list
func (suite *pacseekTestSuite) pickProvider(ps *UI, screen tcell.SimulationScreen, provider string) {
	suite.waitFor(ps, "provider list", ps.inAiList)
	ps.app.QueueUpdateDraw(func() {
		for i, option := range aiOptions {
			if option.provider == provider {
				ps.aiSetupList.SetCurrentItem(i)
			}
		}
	})
	press(screen, tcell.KeyEnter)
	suite.waitFor(ps, "provider form", ps.inAiForm)
}

func setField(ps *UI, label, text string) {
	ps.app.QueueUpdate(func() { ps.aiSetupForm.GetFormItemByLabel(label).(*tview.InputField).SetText(text) })
}

// presses a button of the provider form
func pressButton(ps *UI, screen tcell.SimulationScreen, label string) {
	ps.app.QueueUpdateDraw(func() {
		ps.aiSetupForm.SetFocus(ps.aiSetupForm.GetFormItemCount() + ps.aiSetupForm.GetButtonIndex(label))
		ps.app.SetFocus(ps.aiSetupForm)
	})
	press(screen, tcell.KeyEnter)
}

func (suite *pacseekTestSuite) TestAiSetupAsksFirst() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	ps, screen := suite.startUI(config.Defaults(), args.Flags{})

	press(screen, tcell.KeyCtrlT)
	suite.waitFor(ps, "question", func() bool { return ps.aiSetup != nil })
	ps.app.QueueUpdate(func() { suite.False(ps.aiSearch) })

	press(screen, tcell.KeyEnter) // Yes
	suite.waitFor(ps, "provider list", ps.inAiList)
	ps.app.QueueUpdate(func() { suite.Equal(len(aiOptions), ps.aiSetupList.GetItemCount()) })

	// keys of the screen behind the menu do nothing
	press(screen, tcell.KeyCtrlS, tcell.KeyCtrlT)
	ps.app.QueueUpdate(func() {
		suite.True(ps.inAiList())
		suite.False(ps.aiSearch)
	})

	press(screen, tcell.KeyEscape)
	suite.waitFor(ps, "closed", func() bool { return ps.aiSetup == nil && ps.inputSearch.HasFocus() })

	// "No" keeps the normal search
	press(screen, tcell.KeyCtrlT)
	suite.waitFor(ps, "question", func() bool { return ps.aiSetup != nil })
	press(screen, tcell.KeyTab, tcell.KeyEnter)
	suite.waitFor(ps, "closed", func() bool { return ps.aiSetup == nil && !ps.aiSearch })
}

func (suite *pacseekTestSuite) TestAiSetupTestAndSave() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	ps, screen := suite.startUI(config.Defaults(), args.Flags{})

	press(screen, tcell.KeyCtrlT, tcell.KeyEnter)
	suite.pickProvider(ps, screen, config.AiCommandProvider)

	// a failing test shows why
	setField(ps, "Command: ", "echo no login >&2; exit 1")
	pressButton(ps, screen, "Test")
	suite.waitFor(ps, "error", func() bool { return strings.Contains(ps.aiResult(), "no login") })

	setField(ps, "Command: ", "echo OK [red]")
	pressButton(ps, screen, "Test")
	suite.waitFor(ps, "reply", func() bool { return strings.Contains(ps.aiResult(), "Works. The AI replied: OK [red]") })

	pressButton(ps, screen, "Save")
	suite.waitFor(ps, "saved", func() bool { return ps.aiSetup == nil && ps.aiSearch })
	conf, err := config.Load()
	suite.Nil(err, err)
	suite.Equal(config.AiCommandProvider, conf.AiProvider)
	suite.Equal("echo OK [red]", conf.AiCommand)
}

func (suite *pacseekTestSuite) TestAiSetupKeepsKeysApart() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	ps, screen := suite.startUI(config.Defaults(), args.Flags{})
	press(screen, tcell.KeyCtrlT, tcell.KeyEnter)
	suite.pickProvider(ps, screen, config.AiGemini)

	ps.app.QueueUpdate(func() {
		suite.Equal("gemini-3.8-flash", ps.aiSetupForm.GetFormItemByLabel("Model: ").(*tview.InputField).GetText())
	})
	setField(ps, "API key: ", " secret-key ")
	pressButton(ps, screen, "Save")
	suite.waitFor(ps, "saved", func() bool { return ps.aiSetup == nil })

	suite.Equal("secret-key", config.LoadAiKey(config.AiGemini))
	suite.Equal("", config.LoadAiKey(config.AiClaudeApi))
	b, err := os.ReadFile(path.Join(os.Getenv("XDG_CONFIG_HOME"), "pacseek", "config.json"))
	suite.Nil(err, err)
	suite.NotContains(string(b), "secret-key")
}

func (suite *pacseekTestSuite) TestAiSetupDropsLateTestResult() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	ps, screen := suite.startUI(config.Defaults(), args.Flags{})
	press(screen, tcell.KeyCtrlT, tcell.KeyEnter)
	suite.pickProvider(ps, screen, config.AiCommandProvider)
	setField(ps, "Command: ", "sleep 1; echo OK")
	pressButton(ps, screen, "Test")

	press(screen, tcell.KeyEscape) // back to the list
	suite.pickProvider(ps, screen, config.AiClaudeCli)
	time.Sleep(1500 * time.Millisecond)
	ps.app.QueueUpdate(func() { suite.Equal("", ps.aiResult()) })
}

func (suite *pacseekTestSuite) TestAiFlagAsksFirst() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.DisableAur = true
	ps, screen := suite.startUI(conf, args.Flags{SearchTerm: "manage packages", AiSearch: true})
	suite.waitFor(ps, "question", func() bool { return ps.aiSetup != nil })

	press(screen, tcell.KeyEnter)
	suite.pickProvider(ps, screen, config.AiCommandProvider)
	setField(ps, "Command: ", "echo pacman")
	pressButton(ps, screen, "Save")

	// the search from the command line runs now
	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	suite.Equal([]string{"pacman"}, ps.listedPackages())
}

func (suite *pacseekTestSuite) TestSettingsOpenAiSetup() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	ps, screen := suite.startUI(config.Defaults(), args.Flags{ShowSettings: true})
	var field *tview.InputField
	ps.app.QueueUpdateDraw(func() {
		field = ps.formSettings.GetFormItemByLabel("AI search model: ").(*tview.InputField)
		suite.Contains(field.GetText(), "not set up")
		ps.formSettings.SetFocus(ps.formSettings.GetFormItemIndex("AI search model: "))
		ps.app.SetFocus(ps.formSettings)
	})

	// it can't be typed in, ENTER opens the menu
	screen.InjectKey(tcell.KeyRune, 'x', tcell.ModNone)
	press(screen, tcell.KeyEnter)
	suite.pickProvider(ps, screen, config.AiClaudeCli)
	setField(ps, "Model: ", "haiku")
	pressButton(ps, screen, "Save")

	suite.waitFor(ps, "back in the settings", func() bool { return ps.aiSetup == nil && ps.formSettings.HasFocus() })
	ps.app.QueueUpdate(func() {
		suite.Equal("Claude CLI, haiku (ENTER to change)", field.GetText())
		suite.False(ps.aiSearch)
		ps.saveSettings(false) // keeps what the menu has saved
	})
	conf, err := config.Load()
	suite.Nil(err, err)
	suite.Equal(config.AiClaudeCli, conf.AiProvider)
	suite.Equal("haiku", conf.AiModel)
}

func (suite *pacseekTestSuite) TestAiSetupKeepsFocusWhenResultsArrive() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.AiProvider, conf.AiCommand = config.AiCommandProvider, "sleep 1; echo pacman"
	conf.DisableAur = true
	ps, _ := suite.startUI(conf, args.Flags{SearchTerm: "manage packages", AiSearch: true})
	ps.app.QueueUpdateDraw(func() {
		ps.showSettings()
		ps.showAiSetup(nil)
	})

	suite.Eventually(func() bool { return len(ps.listedPackages()) > 0 }, 5*time.Second, 20*time.Millisecond)
	ps.app.QueueUpdate(func() { suite.True(ps.inAiList()) })
}

func (suite *pacseekTestSuite) TestAiSetupClickBelowButtons() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	ps, screen := suite.startUI(config.Defaults(), args.Flags{})
	press(screen, tcell.KeyCtrlT, tcell.KeyEnter)
	suite.pickProvider(ps, screen, config.AiClaudeCli)

	screen.InjectMouse(10, 30, tcell.Button1, tcell.ModNone)
	screen.InjectMouse(10, 30, tcell.ButtonNone, tcell.ModNone)
	time.Sleep(200 * time.Millisecond)
	press(screen, tcell.KeyEscape)
	suite.waitFor(ps, "back in the list", ps.inAiList)
}

func (suite *pacseekTestSuite) TestAiSetupKeyStaysWithItsUrl() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	suite.Require().Nil(config.SaveAiKey(config.AiOwnApi, "first-key"))
	conf := config.Defaults()
	conf.AiProvider, conf.AiUrl, conf.AiModel = config.AiOwnApi, "https://first.example/v1", "m"
	ps, _ := suite.startUI(conf, args.Flags{})
	ps.app.QueueUpdateDraw(func() { ps.showAiSetup(nil) })
	ps.app.QueueUpdateDraw(func() { ps.showAiForm(aiOptions[4], nil) })
	key := func() (text string) {
		ps.app.QueueUpdate(func() { text = ps.aiSetupForm.GetFormItemByLabel("API key: ").(*tview.InputField).GetText() })
		return
	}

	suite.Equal("first-key", key())
	setField(ps, "API URL: ", "https://second.example/v1")
	suite.Equal("", key())
	setField(ps, "API URL: ", "https://first.example/v1")
	suite.Equal("first-key", key())
}

func (suite *pacseekTestSuite) TestAiSetupFailedSave() {
	dir := suite.T().TempDir()
	suite.T().Setenv("XDG_CONFIG_HOME", dir)
	suite.Require().Nil(os.MkdirAll(path.Join(dir, "pacseek"), 0755))
	suite.Require().Nil(os.WriteFile(path.Join(dir, "pacseek", "config.json"), []byte("{"), 0644))
	ps, screen := suite.startUI(config.Defaults(), args.Flags{})
	press(screen, tcell.KeyCtrlT, tcell.KeyEnter)
	suite.pickProvider(ps, screen, config.AiClaudeCli)

	pressButton(ps, screen, "Save")
	suite.waitFor(ps, "error", func() bool { return strings.Contains(ps.aiResult(), "Error") })
	ps.app.QueueUpdate(func() { suite.Equal("", ps.conf.AiProvider) })
}

func (suite *pacseekTestSuite) TestAiFlagDeclined() {
	suite.T().Setenv("XDG_CONFIG_HOME", suite.T().TempDir())
	conf := config.Defaults()
	conf.DisableAur = true
	ps, screen := suite.startUI(conf, args.Flags{SearchTerm: "glibc", AiSearch: true})
	suite.waitFor(ps, "question", func() bool { return ps.aiSetup != nil })
	press(screen, tcell.KeyTab, tcell.KeyEnter) // No

	// a normal search instead
	suite.Eventually(func() bool { return util.SliceContains(ps.listedPackages(), "glibc") }, 5*time.Second, 20*time.Millisecond)
}
