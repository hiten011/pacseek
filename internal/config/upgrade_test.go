package config

import (
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoadUpgradesAurRpcUrl(t *testing.T) {
	const official = "https://aur.archlinux.org/rpc"
	assert.Equal(t, official, Defaults().AurRpcUrl)

	cases := []struct {
		name string
		url  string
		exp  string
	}{
		{"default until 1.7.7", "https://server.moson.rocks/rpc", official},
		{"default until 1.8.7", "https://aurapi.moson.org/rpc", official},
		{"custom", "http://localhost:10666/rpc", "http://localhost:10666/rpc"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			dir := path.Join(os.Getenv("XDG_CONFIG_HOME"), "pacseek")
			assert.Nil(t, os.Mkdir(dir, 0755))
			assert.Nil(t, os.WriteFile(path.Join(dir, "config.json"), []byte(`{"AurRpcUrl": "`+c.url+`"}`), 0644))

			s, err := Load()
			assert.Nil(t, err)
			assert.Equal(t, c.exp, s.AurRpcUrl)
		})
	}
}
