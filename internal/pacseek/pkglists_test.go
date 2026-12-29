package pacseek

import (
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUpdateAurList(t *testing.T) {
	status := http.StatusOK
	content := `[
		{"Name":"few","Description":"Has a | and\na new line","NumVotes":1,"Popularity":0.5,"LastModified":0,"OutOfDate":5},
		{"Name":"many","Description":null,"Keywords":["a","b"],"NumVotes":20,"Popularity":7.123,"LastModified":1793204447,"OutOfDate":null}
	]`
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(status)
		gz := gzip.NewWriter(w)
		gz.Write([]byte(content))
		gz.Close()
	}))
	defer srv.Close()
	dir := t.TempDir()
	file := path.Join(dir, "aur_packages.txt")

	// nothing to fall back to
	status = http.StatusBadGateway
	assert.ErrorContains(t, updateAurList(srv.URL, dir, time.Second), "502")
	status = http.StatusOK

	// most popular first
	exp := "many |  | a,b | 20 | 7.12 | 2026-10-28 | no\nfew | Has a / and a new line |  | 1 | 0.50 | 1970-01-01 | yes\n"
	assert.Nil(t, updateAurList(srv.URL, dir, time.Second))
	b, err := os.ReadFile(file)
	assert.Nil(t, err)
	assert.Equal(t, exp, string(b))

	// not downloaded again on the same day
	requests = 0
	assert.Nil(t, updateAurList(srv.URL, dir, time.Second))
	assert.Equal(t, 0, requests)

	// an old list is better than none. Failed downloads don't damage it
	old := time.Now().Add(-25 * time.Hour)
	for _, broken := range []string{`[{"Name":"few"},`, `[]`, `nonsense`} {
		content = broken
		assert.Nil(t, os.Chtimes(file, old, old))
		assert.Nil(t, updateAurList(srv.URL, dir, time.Second))
		b, _ = os.ReadFile(file)
		assert.Equal(t, exp, string(b))

		// don't let every search wait for a server that doesn't work
		assert.Nil(t, updateAurList(srv.URL, dir, time.Second))
	}
	assert.Equal(t, 3, requests)

	// updated after a day
	content = `[{"Name":"new"}]`
	assert.Nil(t, os.Chtimes(file, old, old))
	assert.Nil(t, updateAurList(srv.URL, dir, time.Second))
	b, _ = os.ReadFile(file)
	assert.True(t, strings.HasPrefix(string(b), "new | "))

	// no temporary files are left
	entries, _ := os.ReadDir(dir)
	assert.Len(t, entries, 1)
}

func TestSearchPackageList(t *testing.T) {
	dir := t.TempDir()
	assert.Nil(t, os.WriteFile(path.Join(dir, "aur_packages.txt"), []byte("kdenlive | Video editor\nyay | AUR helper\n"+strings.Repeat("many | x\n", 60)), 0644))

	res, err := searchPackageList(dir, "aur_packages.txt", "video|HELPER")
	assert.Nil(t, err)
	assert.Equal(t, "kdenlive | Video editor\nyay | AUR helper", res)

	res, err = searchPackageList(dir, "aur_packages.txt", "nonsense")
	assert.Nil(t, err)
	assert.Equal(t, "No matches", res)

	res, err = searchPackageList(dir, "aur_packages.txt", "^many")
	assert.Nil(t, err)
	assert.Equal(t, 50, strings.Count(res, "many | x"))
	assert.Contains(t, res, "more matches")

	// nok
	_, err = searchPackageList(dir, "aur_packages.txt", "(")
	assert.NotNil(t, err)
	_, err = searchPackageList(dir, "official_packages.txt", "x")
	assert.NotNil(t, err)
	for _, file := range []string{"/etc/passwd", "../aur_packages.txt", ""} {
		_, err = searchPackageList(dir, file, "root")
		assert.ErrorContains(t, err, "unknown file")
	}
}

func (suite *pacseekTestSuite) TestWriteOfficialList() {
	h, err := initPacmanDbs("/var/lib/pacman", "/etc/pacman.conf", []string{})
	suite.Nil(err, err)
	dir := suite.T().TempDir()

	suite.Nil(writeOfficialList(h, dir))
	res, err := searchPackageList(dir, "official_packages.txt", "^glibc \\|")
	suite.Nil(err, err)
	suite.Equal("glibc | GNU C Library | core", res)

	// "base" has been installed explicitly, "glibc" is a dependency
	installed := getExplicitlyInstalled(h)
	suite.Contains(installed, "base")
	suite.NotContains(installed, "glibc")
}
