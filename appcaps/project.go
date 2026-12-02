package appcaps

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"kxbuildfix/internal/kx"

	"howett.net/plist"
)

// Target is one target of an Xcode project with its entitlements file.
type Target struct {
	Name             string         `json:"name"`
	ProductType      string         `json:"productType"`
	BundleID         string         `json:"bundleID"`
	EntitlementsFile string         `json:"entitlementsFile,omitempty"`
	Entitlements     map[string]any `json:"entitlements,omitempty"`
	// every entitlements file the target uses across all configurations
	AllEntitlementsFiles []string `json:"-"`
	Error                string   `json:"error,omitempty"`
}

func (t Target) Kind() string {
	switch {
	case strings.Contains(t.ProductType, "app-extension"):
		return "扩展"
	case strings.HasSuffix(t.ProductType, ".application"):
		return "App"
	case strings.Contains(t.ProductType, "application"):
		return "内嵌 App"
	default:
		return "其他"
	}
}

// findXcodeproj accepts an .xcodeproj, an .xcworkspace or a directory (the
// project dir, or a Flutter root with ios/) and returns the app's .xcodeproj.
func findXcodeproj(p string) (string, error) {
	p = strings.TrimRight(p, "/")
	if strings.HasSuffix(p, ".xcodeproj") {
		return p, nil
	}
	dirs := []string{p, filepath.Join(p, "ios")}
	if strings.HasSuffix(p, ".xcworkspace") {
		dirs = []string{filepath.Dir(p)}
	}
	for _, d := range dirs {
		matches, _ := filepath.Glob(filepath.Join(d, "*.xcodeproj"))
		var found []string
		for _, m := range matches {
			if filepath.Base(m) != "Pods.xcodeproj" {
				found = append(found, m)
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			return "", fmt.Errorf("%s 下有多个工程，请直接给 .xcodeproj：%s", d, strings.Join(found, "、"))
		}
	}
	return "", fmt.Errorf("%s 下没找到 .xcodeproj", p)
}

func isProjectPath(p string) bool {
	if strings.HasSuffix(p, ".ipa") {
		return false
	}
	st, err := os.Stat(p)
	if err != nil || !st.IsDir() {
		return false
	}
	return !strings.HasSuffix(strings.TrimRight(p, "/"), ".app")
}

type settingsDump struct {
	ConfigurationNames []string `json:"configurationNames"`
	Targets            []struct {
		GUID        string `json:"guid"`
		Name        string `json:"name"`
		ProductType string `json:"productType"`
	} `json:"targets"`
	Resolved map[string]map[string]map[string]struct {
		V string `json:"v"`
	} `json:"resolved"`
}

// listTargets reads the project's targets through `kxbuild project settings
// dump`, taking bundle ID and entitlements from the given configuration.
func listTargets(xcodeproj, config string) ([]Target, error) {
	cmd := exec.Command(kx.Build(), "project", "settings", "dump", xcodeproj)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("kxbuild project settings dump 失败：%v\n%s", err, stderr.String())
	}
	// kxbuild may print warnings (e.g. a missing Pods.xcodeproj) before the JSON.
	start := bytes.IndexByte(out, '{')
	if start < 0 {
		return nil, fmt.Errorf("kxbuild 的输出里没有 JSON：\n%s", out)
	}
	var d settingsDump
	if err := json.Unmarshal(out[start:], &d); err != nil {
		return nil, fmt.Errorf("读 kxbuild 输出：%w", err)
	}
	if config == "" {
		config = "Release"
	}
	if !contains(d.ConfigurationNames, config) {
		return nil, fmt.Errorf("工程里没有配置 %s，有：%s", config, strings.Join(d.ConfigurationNames, "、"))
	}
	var targets []Target
	for _, dt := range d.Targets {
		t := Target{Name: dt.Name, ProductType: dt.ProductType}
		byConfig := d.Resolved[dt.GUID]
		cur := byConfig[config]
		t.BundleID = cur["PRODUCT_BUNDLE_IDENTIFIER"].V
		srcroot := cur["SRCROOT"].V
		seen := map[string]bool{}
		for _, c := range d.ConfigurationNames {
			s := byConfig[c]
			if f := s["CODE_SIGN_ENTITLEMENTS"].V; f != "" {
				abs := absUnder(s["SRCROOT"].V, f)
				if !seen[abs] {
					seen[abs] = true
					t.AllEntitlementsFiles = append(t.AllEntitlementsFiles, abs)
				}
			}
		}
		sort.Strings(t.AllEntitlementsFiles)
		if f := cur["CODE_SIGN_ENTITLEMENTS"].V; f != "" {
			t.EntitlementsFile = absUnder(srcroot, f)
			m, err := readPlistFile(t.EntitlementsFile)
			if err != nil {
				t.Error = err.Error()
			}
			t.Entitlements = m
		}
		targets = append(targets, t)
	}
	return targets, nil
}

func absUnder(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

func readPlistFile(p string) (map[string]any, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	m, err := readPlist(data)
	if err != nil {
		return nil, fmt.Errorf("%s：%w", p, err)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func writePlistFile(p string, m map[string]any) error {
	data, err := plist.MarshalIndent(m, plist.XMLFormat, "\t")
	if err != nil {
		return err
	}
	// Xcode writes the top-level <dict> unindented; match it to keep diffs small.
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, "\t")
	}
	data = []byte(strings.Join(lines, "\n"))
	st, err := os.Stat(p)
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(data, '\n'), st.Mode().Perm())
}

// removeKeys deletes entitlement keys from a file and returns which ones were there.
func removeKeys(file string, keys []string, dryRun bool) ([]string, error) {
	m, err := readPlistFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var hit []string
	for _, k := range keys {
		if _, ok := m[k]; ok {
			hit = append(hit, k)
			delete(m, k)
		}
	}
	if len(hit) == 0 || dryRun {
		return hit, nil
	}
	return hit, writePlistFile(file, m)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
