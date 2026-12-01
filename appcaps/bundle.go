package appcaps

import (
	"archive/zip"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"howett.net/plist"
)

// Bundle is one signed bundle inside an .ipa / .app: the app itself, an app
// extension, a watch app, an App Clip.
type Bundle struct {
	Dir            string         `json:"dir"`
	BundleID       string         `json:"bundleID"`
	Executable     string         `json:"executable"`
	ExtensionPoint string         `json:"extensionPoint,omitempty"`
	Signed         bool           `json:"signed"`
	Entitlements   map[string]any `json:"entitlements,omitempty"`
	Profile        *Profile       `json:"profile,omitempty"`
	Error          string         `json:"error,omitempty"`
}

type Profile struct {
	Name         string         `json:"name"`
	AppID        string         `json:"appID"`
	Entitlements map[string]any `json:"entitlements"`
}

func (b Bundle) Kind() string {
	switch {
	case strings.HasSuffix(b.Dir, ".appex"):
		return "扩展"
	case strings.Count(b.Dir, ".app/") > 0:
		return "内嵌 App"
	default:
		return "App"
	}
}

// openBundleFS returns a file system holding the bundles of an .ipa or a
// directory .app, and the closer to call when done.
func openBundleFS(p string) (fs.FS, func(), error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, nil, err
	}
	if st.IsDir() {
		if !strings.HasSuffix(strings.TrimRight(p, "/"), ".app") {
			return nil, nil, fmt.Errorf("%s 不是 .app 目录", p)
		}
		abs, _ := filepath.Abs(p)
		return os.DirFS(filepath.Dir(abs)), func() {}, nil
	}
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, nil, fmt.Errorf("打不开 %s：%w", p, err)
	}
	return zr, func() { zr.Close() }, nil
}

func isBundleDir(name string) bool {
	return strings.HasSuffix(name, ".app") || strings.HasSuffix(name, ".appex")
}

// listBundles finds every .app / .appex that has an Info.plist, outermost first.
func listBundles(fsys fs.FS) ([]Bundle, error) {
	var dirs []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		base := path.Base(p)
		if strings.HasSuffix(base, ".framework") || base == "_CodeSignature" {
			return fs.SkipDir
		}
		if isBundleDir(base) {
			if _, err := fs.Stat(fsys, path.Join(p, "Info.plist")); err == nil {
				dirs = append(dirs, p)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return nil, errors.New("里面没有找到 .app")
	}
	sort.Slice(dirs, func(i, j int) bool {
		if strings.Count(dirs[i], "/") != strings.Count(dirs[j], "/") {
			return strings.Count(dirs[i], "/") < strings.Count(dirs[j], "/")
		}
		return dirs[i] < dirs[j]
	})
	out := make([]Bundle, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, readBundle(fsys, d))
	}
	return out, nil
}

func readPlist(data []byte) (map[string]any, error) {
	var m map[string]any
	if _, err := plist.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func readBundle(fsys fs.FS, dir string) Bundle {
	b := Bundle{Dir: dir}
	data, err := fs.ReadFile(fsys, path.Join(dir, "Info.plist"))
	if err != nil {
		b.Error = err.Error()
		return b
	}
	info, err := readPlist(data)
	if err != nil {
		b.Error = "Info.plist：" + err.Error()
		return b
	}
	b.BundleID, _ = info["CFBundleIdentifier"].(string)
	b.Executable, _ = info["CFBundleExecutable"].(string)
	if ext, ok := info["NSExtension"].(map[string]any); ok {
		b.ExtensionPoint, _ = ext["NSExtensionPointIdentifier"].(string)
	}
	if prov, err := fs.ReadFile(fsys, path.Join(dir, "embedded.mobileprovision")); err == nil {
		if m, err := readPlist(profilePlist(prov)); err == nil {
			p := &Profile{}
			p.Name, _ = m["Name"].(string)
			p.Entitlements, _ = m["Entitlements"].(map[string]any)
			p.AppID, _ = p.Entitlements["application-identifier"].(string)
			b.Profile = p
		}
	}
	if b.Executable == "" {
		return b
	}
	bin, err := fs.ReadFile(fsys, path.Join(dir, b.Executable))
	if err != nil {
		b.Error = "读可执行文件：" + err.Error()
		return b
	}
	xml, err := signedEntitlements(bin)
	switch {
	case errors.Is(err, errUnsigned):
	case err != nil:
		b.Error = err.Error()
	default:
		b.Signed = true
		if len(xml) > 0 {
			if m, err := readPlist(xml); err == nil {
				b.Entitlements = m
			}
		}
	}
	return b
}

// matchBundle reports whether a user-given name picks this bundle: the
// directory name with or without its suffix, or the bundle ID.
func matchBundle(b Bundle, name string) bool {
	base := path.Base(b.Dir)
	return name == base || name == strings.TrimSuffix(base, path.Ext(base)) || name == b.BundleID
}

// removeFromIPA writes a copy of src without the given bundle directories.
func removeFromIPA(src, dst string, dirs []string) (int, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".appcaps-*.ipa")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	zw := zip.NewWriter(tmp)
	removed := 0
	for _, f := range zr.File {
		skip := false
		for _, d := range dirs {
			if f.Name == d || strings.HasPrefix(f.Name, d+"/") {
				skip = true
				break
			}
		}
		if skip {
			removed++
			continue
		}
		if err := zw.Copy(f); err != nil {
			tmp.Close()
			return 0, err
		}
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return 0, err
	}
	return removed, os.Rename(tmp.Name(), dst)
}
