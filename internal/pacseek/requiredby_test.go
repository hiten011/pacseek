package pacseek

import (
	"testing"

	"github.com/Jguer/go-alpm/v2"
	"github.com/stretchr/testify/assert"
)

func TestSatisfies(t *testing.T) {
	provides := []alpm.Depend{
		{Name: "sh"},
		{Name: "libfoo.so", Version: "2-64", Mod: alpm.DepModEq},
	}

	cases := []struct {
		name string
		dep  alpm.Depend
		exp  bool
	}{
		{"name", alpm.Depend{Name: "foo", Mod: alpm.DepModAny}, true},
		{"other name", alpm.Depend{Name: "bar", Mod: alpm.DepModAny}, false},
		{"same version", alpm.Depend{Name: "foo", Version: "1.5", Mod: alpm.DepModEq}, true},
		{"minimum version", alpm.Depend{Name: "foo", Version: "1.5", Mod: alpm.DepModGE}, true},
		{"minimum version too high", alpm.Depend{Name: "foo", Version: "1.6", Mod: alpm.DepModGE}, false},
		{"maximum version", alpm.Depend{Name: "foo", Version: "1.5", Mod: alpm.DepModLE}, true},
		{"newer than", alpm.Depend{Name: "foo", Version: "1.5", Mod: alpm.DepModGT}, false},
		{"older than", alpm.Depend{Name: "foo", Version: "1.10", Mod: alpm.DepModLT}, true},
		{"provided", alpm.Depend{Name: "sh", Mod: alpm.DepModAny}, true},
		{"provided without version", alpm.Depend{Name: "sh", Version: "1", Mod: alpm.DepModGE}, false},
		{"provided version", alpm.Depend{Name: "libfoo.so", Version: "2-64", Mod: alpm.DepModEq}, true},
		{"other provided version", alpm.Depend{Name: "libfoo.so", Version: "3-64", Mod: alpm.DepModEq}, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.exp, satisfies("foo", "1.5-1", provides, c.dep))
		})
	}
}

func (suite *pacseekTestSuite) TestInfoPacmanRequiredBy() {
	h, err := initPacmanDbs("/var/lib/pacman", "/etc/pacman.conf", []string{})
	suite.Require().Nil(err, err)

	p := infoPacman(h, true, "bash", "pacman")
	suite.Require().Len(p.Results, 2)
	suite.Contains(p.Results[0].RequiredBy, "base")
	suite.Contains(p.Results[0].RequiredBy, "gzip", "needs \"sh\", which is provided by bash")
	suite.Contains(p.Results[1].RequiredBy, "base")
	suite.NotContains(p.Results[1].RequiredBy, "bash")

	// optional
	suite.Contains(p.Results[0].RequiredBy, "a2jmidid (opt)")

	// disabled
	p = infoPacman(h, false, "bash")
	suite.Empty(p.Results[0].RequiredBy)
}
