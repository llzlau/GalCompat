package main

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	patchDLL   = "MinoriPatch.dll"
	eveTarget  = "12eve_chs.exe"
	fontDLL    = "minori_win10_fix.dll"
	loaderEXE  = "12eve_win10_fix.exe"
	workName   = ".galcompat-minori-v1"
	backupName = "MinoriPatch.original.bak"
	backupFlag = "restore-original"
)

type minoriPlan struct {
	dir, source, loader string
	replace, needKit    bool
}

func planFor(dir string, found map[string]string) (minoriPlan, string) {
	p := minoriPlan{dir: dir}
	file := func(name string) string { return identify(filepath.Join(dir, name), minoriSamples) }
	if found["yorino"] != "" || found["yorinoJP"] != "" {
		if found["yorino"] == "" || found["eve"]+found["kamikaze"]+found["fengdi"] != "" {
			return p, ""
		}
		role := file(patchDLL)
		if role == "original" || role == "" {
			p.replace = role == "original"
			return p, "从本地导入防乱码 DLL 或 gal_patch ZIP。已有原版 DLL 会先备份。"
		}
		return p, ""
	}
	if found["kamikaze"] == "" || file(patchDLL) != "eveDLL" {
		return p, ""
	}
	var steps []string
	switch file(eveTarget) {
	case "":
		p.source = found["kamikaze"]
		steps = append(steps, "复制神风主程序为 "+eveTarget+"，保留原文件。")
	case "kamikaze":
	default:
		return p, ""
	}
	p.loader = found["loader"]
	font := file(fontDLL)
	if p.loader == "" && font == "" && file(loaderEXE) == "" {
		p.needKit = true
		p.loader = loaderEXE
		steps = append(steps, "从本地 12eve_win10_fix.rar 安装启动器和字体补丁。")
	} else if p.loader == "" || font != "font" {
		return p, ""
	}
	return p, strings.Join(steps, "\n")
}

// A local archive is a source of known bytes only. No archive paths are extracted.
func loadPatch(path string) ([]byte, error) {
	if _, err := identity(path, false); err != nil {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		return readSmall(path, 96256)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, entry := range z.File {
		if !strings.EqualFold(filepath.Base(entry.Name), "4.MinoriPatch.dll") {
			continue
		}
		f, e := entry.Open()
		if e != nil {
			return nil, e
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, 96257))
	}
	return nil, errors.New("ZIP 中找不到 4.MinoriPatch.dll")
}

func readSmall(path string, max int64) ([]byte, error) {
	if _, err := identity(path, false); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max+1))
}

func (p minoriPlan) payload(path string) (map[string][]byte, error) {
	files := map[string][]byte{}
	if p.loader == "" {
		b, err := loadPatch(path)
		if err != nil {
			return nil, err
		}
		files[patchDLL] = b
	} else {
		if p.source != "" {
			b, err := readSmall(filepath.Join(p.dir, p.source), 1990656)
			if err != nil {
				return nil, err
			}
			files[eveTarget] = b
		}
		if p.needKit {
			b, err := readSmall(path, 207024)
			if err != nil {
				return nil, err
			}
			// This exact 2017 RAR stores both files uncompressed. Other layouts are refused.
			if len(b) != 207024 || fmt.Sprintf("%x", sha256.Sum256(b)) != "975df9d5dc18007752bb397bc8b61c552645726938bacc5f8b8c5e3df3ceef89" {
				return nil, errors.New("不匹配已验证的神风 Win10 补丁包")
			}
			files[loaderEXE] = b[86267 : 86267+110080]
			files[fontDLL] = b[85 : 85+85504]
		}
	}
	return files, nil
}

var roles = map[string]string{patchDLL: "fixed", eveTarget: "kamikaze", fontDLL: "font", loaderEXE: "loader"}

// Keep one hard link per installed file in the work directory. This gives
// rollback a stable identity without trusting paths supplied by a receipt.
func (p minoriPlan) apply(files map[string][]byte, samples []sample) error {
	if len(files) == 0 {
		return errors.New("没有可安装的文件")
	}
	if _, err := identity(p.dir, true); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(p.dir, ".galcompat-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for name, b := range files {
		if roles[name] == "" {
			return errors.New("不支持的文件")
		}
		path := filepath.Join(stage, name)
		if err = os.WriteFile(path, b, 0600); err != nil {
			return err
		}
		if identify(path, samples) != roles[name] {
			return fmt.Errorf("%s 版本不匹配，未安装", name)
		}
	}
	if p.replace {
		if err = os.WriteFile(filepath.Join(stage, backupFlag), nil, 0600); err != nil {
			return err
		}
	}
	work := filepath.Join(p.dir, workName)
	if err = moveNew(stage, work); err != nil {
		return err
	}
	var added []string
	backup := filepath.Join(work, backupName)
	original := filepath.Join(p.dir, patchDLL)
	saved := false
	rollback := func(cause error) error {
		for _, name := range added {
			dst := filepath.Join(p.dir, name)
			if !samePayload(work, p.dir, name, samples) {
				return errors.Join(cause, errors.New("文件已变化，保留备份"))
			}
			if e := os.Remove(dst); e != nil {
				return errors.Join(cause, e)
			}
		}
		if saved {
			if e := moveNew(backup, original); e != nil {
				return errors.Join(cause, e)
			}
		}
		return errors.Join(cause, moveNew(work, stage))
	}
	if p.replace {
		if identify(original, samples) != "original" {
			return rollback(errors.New("原 DLL 已变化"))
		}
		if err = moveNew(original, backup); err != nil {
			return rollback(err)
		}
		saved = true
	}
	for _, name := range []string{patchDLL, eveTarget, fontDLL, loaderEXE} {
		if _, ok := files[name]; !ok {
			continue
		}
		if err = os.Link(filepath.Join(work, name), filepath.Join(p.dir, name)); err != nil {
			return rollback(err)
		}
		added = append(added, name)
	}
	return nil
}

func samePayload(work, dir, name string, samples []sample) bool {
	a, b := filepath.Join(work, name), filepath.Join(dir, name)
	x, e := os.Lstat(a)
	y, f := os.Lstat(b)
	return e == nil && f == nil && x.Mode().IsRegular() && y.Mode().IsRegular() && os.SameFile(x, y) && identify(b, samples) == roles[name]
}

func restoreMinori(dir string, samples []sample) error {
	work := filepath.Join(dir, workName)
	if _, e := identity(dir, true); e != nil {
		return e
	}
	if _, e := identity(work, true); e != nil {
		return e
	}
	list, err := os.ReadDir(work)
	if err != nil {
		return err
	}
	var names []string
	saved, expected := false, false
	for _, entry := range list {
		n := entry.Name()
		path := filepath.Join(work, n)
		if _, err = identity(path, false); err != nil {
			return err
		}
		if n == backupFlag {
			expected = true
			continue
		}
		if n == backupName && identify(path, samples) == "original" {
			saved = true
			continue
		}
		if roles[n] == "" || identify(path, samples) != roles[n] {
			return fmt.Errorf("%s 未知或已修改，保留现状", n)
		}
		if _, e := os.Lstat(filepath.Join(dir, n)); !os.IsNotExist(e) && !samePayload(work, dir, n, samples) {
			return fmt.Errorf("%s 已被替换，保留现状", n)
		}
		names = append(names, n)
	}
	if expected && !saved {
		return errors.New("找不到原版 DLL 备份，保留现有文件")
	}
	for _, n := range names {
		if samePayload(work, dir, n, samples) {
			if err = os.Remove(filepath.Join(dir, n)); err != nil {
				return err
			}
		}
		if err = os.Remove(filepath.Join(work, n)); err != nil {
			return err
		}
	}
	if expected {
		if err = os.Remove(filepath.Join(work, backupFlag)); err != nil {
			return err
		}
	}
	if saved {
		if err = moveNew(filepath.Join(work, backupName), filepath.Join(dir, patchDLL)); err != nil {
			return err
		}
	}
	return os.Remove(work)
}
