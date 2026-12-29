package args

import (
	"os"
	"testing"

	"github.com/pborman/getopt/v2"
	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		desc     bool
		term     string
		settings bool
	}{
		{"flag with search term", []string{"-d", "pdf"}, true, "pdf", false},
		{"without flag", []string{"pdf"}, false, "pdf", false},
		{"settings flag alone", []string{"-s"}, false, "", true},
		{"settings flag with search term", []string{"-s", "pdf"}, false, "pdf", true},
	}

	oldArgs, oldCommandLine := os.Args, getopt.CommandLine
	defer func() { os.Args, getopt.CommandLine = oldArgs, oldCommandLine }()

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			getopt.CommandLine = getopt.New()
			os.Args = append([]string{"pacseek"}, c.args...)

			flags := Parse()

			assert.False(t, flags.Help)
			assert.Equal(t, c.desc, flags.SearchDescription)
			assert.Equal(t, c.term, flags.SearchTerm)
			assert.Equal(t, c.settings, flags.ShowSettings)
		})
	}
}

func TestParseAiSearch(t *testing.T) {
	cases := []struct {
		name string
		args []string
		ai   bool
		term string
	}{
		{"flag with description", []string{"--ai", "edit videos"}, true, "edit videos"},
		{"without quotes", []string{"--ai", "edit", "videos"}, true, "edit videos"},
		{"flag only", []string{"--ai"}, true, ""},
		{"without flag", []string{"pdf"}, false, "pdf"},
	}

	oldArgs, oldCommandLine := os.Args, getopt.CommandLine
	defer func() { os.Args, getopt.CommandLine = oldArgs, oldCommandLine }()

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			getopt.CommandLine = getopt.New()
			os.Args = append([]string{"pacseek"}, c.args...)

			flags := Parse()

			assert.False(t, flags.Help)
			assert.Equal(t, c.ai, flags.AiSearch)
			assert.Equal(t, c.term, flags.SearchTerm)
		})
	}
}
