package pacseek

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Jguer/go-alpm/v2"
	"github.com/moson-mo/pacseek/internal/util"
)

// package lists for the AI search, one package per line
const (
	officialList   = "official_packages.txt"
	aurList        = "aur_packages.txt"
	aurListMaxAge  = 24 * time.Hour
	listMaxMatches = 50
)

// keeps a package on a single line and the columns intact
var listReplacer = strings.NewReplacer("\n", " ", "\r", " ", "|", "/")

// creates or updates our package lists. Returns their directory and the packages the user has installed
func (ps *UI) preparePackageLists() (string, []string, error) {
	dir, err := packageListDir()
	if err != nil {
		return "", nil, err
	}

	ps.locker.Lock()
	err = writeOfficialList(ps.alpmHandle, dir)
	installed := getExplicitlyInstalled(ps.alpmHandle)
	ps.locker.Unlock()
	if err != nil {
		return "", nil, err
	}

	if ps.conf.DisableAur {
		os.Remove(path.Join(dir, aurList))
		return dir, installed, nil
	}
	return dir, installed, updateAurList(UrlAurList, dir, aiTimeout)
}

// returns the directory with our package lists and creates it if needed
func packageListDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = path.Join(dir, "/pacseek")
	return dir, os.MkdirAll(dir, 0755)
}

// writes a package list. It is replaced at once, another search might be reading it
func writePackageList(dir, file string, lines []string) error {
	tmp, err := os.CreateTemp(dir, file+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	_, err = tmp.WriteString(strings.Join(lines, ""))
	if errClose := tmp.Close(); err == nil {
		err = errClose
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path.Join(dir, file))
}

// writes the list of all packages in the repositories
func writeOfficialList(h *alpm.Handle, dir string) error {
	dbs, err := h.SyncDBs()
	if err != nil {
		return err
	}

	lines := []string{}
	for _, db := range dbs.Slice() {
		for _, pkg := range db.PkgCache().Slice() {
			lines = append(lines, fmt.Sprintf("%s | %s | %s\n", pkg.Name(), listReplacer.Replace(pkg.Description()), db.Name()))
		}
	}
	return writePackageList(dir, officialList, lines)
}

// downloads the list of all AUR packages if ours is too old
func updateAurList(url, dir string, timeout time.Duration) error {
	file := path.Join(dir, aurList)
	info, errOld := os.Stat(file)
	if errOld == nil && time.Since(info.ModTime()) < aurListMaxAge {
		return nil
	}

	lines, err := downloadAurList(url, timeout)
	if err == nil {
		err = writePackageList(dir, aurList, lines)
	}
	if err != nil && errOld != nil {
		return errors.New("AUR package list: " + err.Error())
	}
	// an old list is better than none. Try again tomorrow, not with every search
	if err != nil {
		return os.Chtimes(file, time.Now(), time.Now())
	}
	return nil
}

// downloads the metadata of all AUR packages and returns our list, most popular packages first
func downloadAurList(url string, timeout time.Duration) ([]string, error) {
	client := http.Client{
		Timeout: timeout,
	}

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "pacseek/"+version)

	r, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	defer r.Body.Close()

	if r.StatusCode != http.StatusOK {
		return nil, errors.New(r.Status)
	}

	gz, err := gzip.NewReader(r.Body)
	if err != nil {
		return nil, err
	}

	// decode one package at a time, all of them would need a lot of memory
	dec := json.NewDecoder(gz)
	if _, err = dec.Token(); err != nil {
		return nil, err
	}
	packages := []struct {
		line       string
		popularity float64
	}{}
	for dec.More() {
		var pkg InfoRecord
		if err = dec.Decode(&pkg); err != nil {
			return nil, err
		}
		outdated := "no"
		if pkg.OutOfDate != 0 {
			outdated = "yes"
		}
		packages = append(packages, struct {
			line       string
			popularity float64
		}{fmt.Sprintf("%s | %s | %s | %d | %.2f | %s | %s\n",
			pkg.Name,
			listReplacer.Replace(pkg.Description),
			listReplacer.Replace(strings.Join(pkg.Keywords, ",")),
			pkg.NumVotes,
			pkg.Popularity,
			time.Unix(int64(pkg.LastModified), 0).UTC().Format("2006-01-02"),
			outdated), pkg.Popularity})
	}
	if _, err = dec.Token(); err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		return nil, errors.New("no packages found")
	}

	sort.SliceStable(packages, func(i, j int) bool {
		return packages[i].popularity > packages[j].popularity
	})
	lines := make([]string, len(packages))
	for i, pkg := range packages {
		lines[i] = pkg.line
	}
	return lines, nil
}

// returns the names of all packages that have not been installed as a dependency
func getExplicitlyInstalled(h *alpm.Handle) []string {
	installed := []string{}
	local, err := h.LocalDB()
	if err != nil {
		return installed
	}

	for _, pkg := range local.PkgCache().Slice() {
		if pkg.Reason() == alpm.PkgReasonExplicit {
			installed = append(installed, pkg.Name())
		}
	}
	return installed
}

// searches one of our package lists with a regular expression, ignoring case
func searchPackageList(dir, file, pattern string) (string, error) {
	// the file name comes from the AI
	if !util.SliceContains([]string{officialList, aurList}, file) {
		return "", errors.New("unknown file: " + file)
	}
	regex, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return "", err
	}

	f, err := os.Open(path.Join(dir, file))
	if err != nil {
		return "", err
	}
	defer f.Close()

	matches := []string{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if !regex.MatchString(scanner.Text()) {
			continue
		}
		if len(matches) == listMaxMatches {
			matches = append(matches, "... more matches, use a more specific pattern")
			break
		}
		matches = append(matches, scanner.Text())
	}
	if err = scanner.Err(); err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "No matches", nil
	}
	return strings.Join(matches, "\n"), nil
}
