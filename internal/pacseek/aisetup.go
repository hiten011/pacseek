package pacseek

import (
	"errors"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/moson-mo/pacseek/internal/config"
	"github.com/rivo/tview"
)

const aiTestTimeout = 90 * time.Second

// an entry of the AI setup menu and the fields it asks for
type aiOption struct {
	provider, title, about   string
	url, key, model, command bool
	defaultModel             string
}

var aiOptions = []aiOption{
	{provider: config.AiAgy, title: "Antigravity CLI (agy)", about: `Sign in with "agy login" first. Empty model: the one of agy`, model: true},
	{provider: config.AiGemini, title: "Gemini API (Antigravity models)", about: "Needs a Gemini API key", key: true, model: true, defaultModel: "gemini-3.8-flash"},
	{provider: config.AiClaudeApi, title: "Claude API", about: "Needs an Anthropic API key, billed to your account", key: true, model: true, defaultModel: "claude-sonnet-5-6"},
	{provider: config.AiClaudeCli, title: "Claude CLI", about: `Sign in with "claude" first`, model: true, defaultModel: "sonnet"},
	{provider: config.AiOwnApi, title: "Own API (OpenAI compatible)", about: "Ollama, OpenRouter, ...: the model has to support tools", url: true, key: true, model: true},
	{provider: config.AiCommandProvider, title: "Own command", about: "Reads the request, prints one \"package | reason\" per line", command: true},
}

// returns true when the AI search can be used. Otherwise offers to set it up and runs "then" afterwards
func (ps *UI) aiReady(then func()) bool {
	if ps.conf.AiProvider != "" {
		return true
	}
	ps.askAiSetup(then)
	return false
}

// asks whether to set up the AI search
func (ps *UI) askAiSetup(then func()) {
	colors := ps.conf.Colors()
	ask := tview.NewModal().
		SetText("AI search is not set up yet.\nDo you want to set up AI?").
		AddButtons([]string{"Yes", "No"}).
		SetBackgroundColor(colors.DefaultBackground).
		SetTextColor(colors.Title).
		SetButtonBackgroundColor(colors.SettingsFieldBackground).
		SetButtonTextColor(colors.SettingsFieldText).
		SetDoneFunc(func(index int, label string) {
			if label == "Yes" {
				ps.showAiSetup(then)
				return
			}
			ps.closeAiSetup()
		})

	ps.aiSetup = ask
	ps.app.SetRoot(ask, true)
}

// shows the list of providers on the whole screen. "done" runs after a provider has been saved
func (ps *UI) showAiSetup(done func()) {
	colors := ps.conf.Colors()
	list := tview.NewList().
		SetMainTextColor(colors.Title).
		SetSecondaryTextColor(colors.SettingsFieldLabel).
		SetSelectedStyle(tcell.StyleDefault.Reverse(true))
	list.SetBackgroundColor(colors.DefaultBackground)
	for _, option := range aiOptions {
		list.AddItem(option.title, option.about, 0, nil)
		if option.provider == ps.conf.AiProvider {
			list.SetCurrentItem(list.GetItemCount() - 1)
		}
	}
	list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		ps.showAiForm(aiOptions[index], done)
	})
	list.SetDoneFunc(ps.closeAiSetup)

	view := tview.NewFlex().SetDirection(tview.FlexRow)
	view.SetBorder(true).
		SetTitleAlign(tview.AlignLeft).
		SetTitleColor(colors.Title).
		SetBorderPadding(1, 0, 1, 1).
		SetBackgroundColor(colors.DefaultBackground)

	ps.aiSetup, ps.aiSetupList = view, list
	ps.showAiList()
	ps.app.SetRoot(view, true)
}

// goes back to the list of providers
func (ps *UI) showAiList() {
	ps.aiSetupTest++ // drop a running test
	ps.aiSetupForm, ps.aiSetupResult = nil, nil

	view := ps.aiSetup.(*tview.Flex)
	view.Clear().
		AddItem(ps.aiSetupList, 0, 1, true).
		SetTitle(" [::b]AI setup - ENTER: choose, ESC: close ")
	ps.app.SetFocus(ps.aiSetupList)
}

// shows the fields of a provider with buttons to test and save them
func (ps *UI) showAiForm(option aiOption, done func()) {
	colors := ps.conf.Colors()
	form := tview.NewForm().
		SetFieldBackgroundColor(colors.SettingsFieldBackground).
		SetFieldTextColor(colors.SettingsFieldText).
		SetButtonBackgroundColor(colors.SettingsFieldBackground).
		SetButtonTextColor(colors.SettingsFieldText).
		SetLabelColor(colors.SettingsFieldLabel)
	form.SetBackgroundColor(colors.DefaultBackground)

	if option.url {
		apiUrl := ps.conf.AiUrl
		if apiUrl == "" {
			apiUrl = "http://localhost:11434/v1" // Ollama
		}
		form.AddInputField("API URL: ", apiUrl, 0, nil, nil)
	}
	if option.key {
		form.AddPasswordField("API key: ", config.LoadAiKey(option.provider), 0, '*', nil)
	}
	if option.model {
		model := option.defaultModel
		if ps.conf.AiProvider == option.provider {
			model = ps.conf.AiModel
		}
		form.AddInputField("Model: ", model, 0, nil, nil)
	}
	if option.command {
		form.AddInputField("Command: ", ps.conf.AiCommand, 0, nil, nil)
	}

	result := tview.NewTextView().SetDynamicColors(true).SetWordWrap(true)
	result.SetBackgroundColor(colors.DefaultBackground)
	// a click would move the focus there and the keys would stop working
	result.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action == tview.MouseLeftDown && result.InRect(event.Position()) {
			return action, nil
		}
		return action, event
	})
	if variable := aiKeyVariables[option.provider]; variable != "" {
		result.SetText("Without a key, " + variable + " is used.")
	}

	// a saved key belongs to its URL, don't send it to another one
	if option.url && option.key {
		savedKey := config.LoadAiKey(option.provider)
		apiUrl := form.GetFormItemByLabel("API URL: ").(*tview.InputField)
		key := form.GetFormItemByLabel("API key: ").(*tview.InputField)
		apiUrl.SetChangedFunc(func(text string) {
			same := strings.TrimSpace(text) == ps.conf.AiUrl
			if same && key.GetText() == "" {
				key.SetText(savedKey)
			} else if !same && key.GetText() == savedKey {
				key.SetText("")
			}
		})
	}

	// returns the fields of the form. Fields which are not shown keep their value
	read := func() (config.Settings, string) {
		conf, key := *ps.conf, ""
		field := func(label string, value *string) {
			if input, ok := form.GetFormItemByLabel(label).(*tview.InputField); ok {
				*value = strings.TrimSpace(input.GetText())
			}
		}
		conf.AiProvider = option.provider
		if !option.model {
			conf.AiModel = ""
		}
		field("API URL: ", &conf.AiUrl)
		field("API key: ", &key)
		field("Model: ", &conf.AiModel)
		field("Command: ", &conf.AiCommand)
		return conf, key
	}

	form.AddButton("Test", func() {
		conf, key := read()
		ps.testAi(conf, key, result)
	})
	form.AddButton("Save", func() {
		conf, key := read()
		if err := ps.saveAi(conf, key, option.key); err != nil {
			result.SetText("[red]Error: " + tview.Escape(err.Error()))
			return
		}
		ps.closeAiSetup()
		ps.displayMessage("AI search is set up: "+option.title, false)
		if done != nil {
			done()
		}
	})
	form.AddButton("Back", ps.showAiList)
	form.SetCancelFunc(ps.showAiList)
	// Up / Down move between the fields, like in the settings
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyDown:
			return tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone)
		case tcell.KeyUp:
			return tcell.NewEventKey(tcell.KeyBacktab, 0, tcell.ModNone)
		}
		return event
	})

	ps.aiSetupForm, ps.aiSetupResult = form, result
	view := ps.aiSetup.(*tview.Flex)
	view.Clear().
		// a line per field, a blank line after each and after the buttons, and the form's padding
		AddItem(form, 2*form.GetFormItemCount()+3, 0, true).
		AddItem(result, 0, 1, false).
		SetTitle(" [::b]" + option.title + " - ESC: back ")
	ps.app.SetFocus(form)
}

// sends a short message the same way as a search does and shows what comes back
func (ps *UI) testAi(conf config.Settings, key string, result *tview.TextView) {
	if key == "" {
		key = aiKeyFromEnv(conf.AiProvider)
	}
	ps.aiSetupTest++
	test := ps.aiSetupTest
	result.SetText("Testing, please wait...")

	go func() {
		answer := ""
		dir, err := packageListDir()
		if err == nil {
			// it has to search like a real request does, a missing permission would go unnoticed otherwise
			answer, err = sendAi(&conf, key, ps.shell, dir, "You are testing the connection.",
				"Search official_packages.txt for the word pacman. Then reply with the single word OK, even if the file is missing.", aiTestTimeout)
		}
		if err == nil && strings.TrimSpace(answer) == "" {
			err = errors.New("the AI sent an empty answer")
		}

		ps.app.QueueUpdateDraw(func() {
			if test != ps.aiSetupTest {
				return
			}
			if err != nil {
				result.SetText("[red]Error: " + tview.Escape(err.Error()))
				return
			}
			result.SetText("[green]Works. The AI replied: " + tview.Escape(strings.TrimSpace(answer)))
		})
	}()
}

// takes over the AI settings and saves them
func (ps *UI) saveAi(conf config.Settings, key string, hasKey bool) error {
	if hasKey {
		if err := config.SaveAiKey(conf.AiProvider, key); err != nil {
			return err
		}
	}
	if err := conf.SaveAi(); err != nil {
		return err
	}
	ps.conf.AiProvider, ps.conf.AiModel, ps.conf.AiUrl, ps.conf.AiCommand = conf.AiProvider, conf.AiModel, conf.AiUrl, conf.AiCommand
	// results of the previous AI
	ps.cacheSearch.Flush()
	if field, ok := ps.formSettings.GetFormItemByLabel(aiSettingsLabel).(*tview.InputField); ok {
		field.SetText(ps.aiSummary())
	}
	return nil
}

// closes the question or the menu
func (ps *UI) closeAiSetup() {
	ps.aiSetupTest++
	ps.aiSetup, ps.aiSetupList, ps.aiSetupForm, ps.aiSetupResult = nil, nil, nil, nil
	ps.app.SetRoot(ps.flexRoot, true)
	if ps.flexRight.GetItem(0) == ps.formSettings {
		ps.app.SetFocus(ps.formSettings)
	} else {
		ps.app.SetFocus(ps.inputSearch)
	}
}

const aiSettingsLabel = "AI search model: "

// what the settings show for the current AI setup
func (ps *UI) aiSummary() string {
	for _, option := range aiOptions {
		if option.provider == ps.conf.AiProvider {
			summary := option.title
			if option.model && ps.conf.AiModel != "" {
				summary += ", " + ps.conf.AiModel
			}
			return summary + " (ENTER to change)"
		}
	}
	return "not set up (ENTER to set up)"
}

// adds the entry of the settings form that opens the menu
func (ps *UI) addAiSettingsField() {
	ps.formSettings.AddInputField(aiSettingsLabel, ps.aiSummary(), 40, nil, nil)
	field := ps.formSettings.GetFormItemByLabel(aiSettingsLabel).(*tview.InputField)
	field.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEnter {
			ps.showAiSetup(nil)
			return nil
		}
		// read-only
		switch event.Key() {
		case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete, tcell.KeyCtrlK, tcell.KeyCtrlU, tcell.KeyCtrlW:
			return nil
		}
		return event
	})
	field.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action == tview.MouseLeftClick && field.InRect(event.Position()) {
			ps.showAiSetup(nil)
			return action, nil
		}
		return action, event
	})
}
