package pacseek

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// names end up in the install command, they must not be able to contain another one
func TestAurSkipsInvalidNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[
			{"Name":"gtk+_2.0@x-1", "PackageBase":"gtk+"},
			{"Name":"a; reboot", "PackageBase":"a"},
			{"Name":"b$(reboot)", "PackageBase":"b"},
			{"Name":"-Rns", "PackageBase":"c"},
			{"Name":"d\nreboot", "PackageBase":"d"},
			{"Name":"", "PackageBase":"e"},
			{"Name":"f", "PackageBase":"f\"; reboot"}
		]}`))
	}))
	defer srv.Close()

	p, err := searchAur(srv.URL, "x", 5000, "Contains", "Name", 20)
	assert.Nil(t, err)
	assert.Len(t, p, 1)
	assert.Equal(t, "gtk+_2.0@x-1", p[0].Name)

	i := infoAur(srv.URL, 5000, "x")
	assert.Equal(t, "", i.Error)
	assert.Len(t, i.Results, 1)
	assert.Equal(t, "gtk+_2.0@x-1", i.Results[0].Name)
	assert.Equal(t, "AUR", i.Results[0].Source)
}
