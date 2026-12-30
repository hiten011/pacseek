# AI setup menu - design

## Why

The AI search started with Claude Code preset. Now nothing is preset: the user picks a model, tries it with a test message and saves it, all inside pacseek.

## What it does

- No AI provider by default. `CTRL+T`, `--ai` or an AI search without one asks "Set up AI?".
- The setup menu lists: Antigravity CLI, Gemini API, Claude API, Claude CLI, Own API, Own command.
  Picking one shows its fields and the buttons Test, Save, Back. `ESC` goes back.
- Test sends one short message that needs a search over the same path a search uses and shows the reply or the error.
- Settings has one entry, `AI search model`, that opens the same menu. It replaces the three AI fields.

## Rules

- API keys typed in the menu go to `~/.config/pacseek/ai-keys.json` (mode 0600), one per provider, never to `config.json`.
  Without one, `ANTHROPIC_API_KEY` / `GEMINI_API_KEY` are used. Own API has no environment fallback.
- A key is not sent over plain http, except to this computer.
- Saved settings keep working. The commands that used to be preset count as not set up.
- A saved Own API key is dropped from the form when the URL changes.
- "Agy API" is the Gemini API, through its OpenAI-compatible endpoint. Own API uses the same code.
- Antigravity CLI has no read-only flag. It searches with shell commands and can't ask for permission when pacseek runs it, so it gets `--settings` for this run that allow commands inside its sandbox only. It works in a throwaway folder with copies of the lists.
- No new dependencies.

## Approaches

1. opencode as the backend: many providers, but it does not run `claude` or `agy`, which were asked for.
2. Go provider libraries (fantasy, catwalk): about 120 dependencies.
3. Own code for the five options (chosen): two API formats and two commands cover them.

No reusable tview setup screen was found, and opencode's is TypeScript, so only its flow (provider, key, model) is followed.
