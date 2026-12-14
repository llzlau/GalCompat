package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	launcher     = "miagete_cht_170416.exe"
	launcherHash = "BE8726CB250271267EBE927294192D43951C3576561141EE5CB8789A3E0FF3EF"
	mfc          = "Microsoft.VC90.MFC"
	manifest     = mfc + ".manifest"
	sxs          = "sxs.dll"
	vcURL        = "https://download.microsoft.com/download/5/d/8/5d8c65cb-c849-4025-8e95-c3966cafd8ae/vcredist_x86.exe"
	vcHash       = "8742BCBF24EF328A72D2A27B693CC7071E38D3BB4B9B44DEC42AA3D2C8D61D92"
	sxsURL       = "https://msdl.microsoft.com/download/symbols/sxs.dll/4300C47A86000/sxs.dll"
)

// The manifest hash includes the local identity adjustment documented in docs/miagete.md.
var hashes = map[string]string{
	sxs:           "335A2B2E9D5F97F3E736B7A03311C0C9C2C1C0FF0A88FBCCAF6DBEC410477658",
	"mfc90.dll":   "A1A6F3E18B097AB046E8771A01F8B727A44348B28B82B5BEB15EE311AD27CDD6",
	"mfc90u.dll":  "0EA4CD410DA764916EA201C0C1E16752E0D3DC9D8571510782AF4AAE62509AF7",
	"mfcm90.dll":  "4E1455F9F205A501AD0079B4B918943A752CD3F3BFECE8B36397E5700C9F09F1",
	"mfcm90u.dll": "06D0444C7C7C84B9DFBB231245368F04529C505DAEFE4FB52CC459E487838008",
	manifest:      "B43AC26405F2A09095FFE38B92C0CFA6B5ED84FE10BA417F9AF8410B98A54C1C",
}

func verify(path, want string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, (32<<20)+1))
	if n > 32<<20 {
		return fmt.Errorf("文件超过校验上限")
	}
	if err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		return fmt.Errorf("%s 文件版本或校验值不匹配", filepath.Base(path))
	}
	return nil
}

func trust(path string) error {
	f := windows.WinTrustFileInfo{FilePath: windows.StringToUTF16Ptr(path)}
	f.Size = uint32(unsafe.Sizeof(f))
	d := windows.WinTrustData{UIChoice: windows.WTD_UI_NONE, UnionChoice: windows.WTD_CHOICE_FILE, FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&f), StateAction: windows.WTD_STATEACTION_VERIFY, ProvFlags: windows.WTD_CACHE_ONLY_URL_RETRIEVAL}
	d.Size = uint32(unsafe.Sizeof(d))
	id := windows.WINTRUST_ACTION_GENERIC_VERIFY_V2
	err := windows.WinVerifyTrustEx(0, &id, &d)
	d.StateAction = windows.WTD_STATEACTION_CLOSE
	windows.WinVerifyTrustEx(0, &id, &d)
	if err != nil {
		return fmt.Errorf("%s 签名验证失败 %w", filepath.Base(path), err)
	}
	return nil
}

func fetch(url, path, hash string) error {
	client := http.Client{Timeout: 90 * time.Second}
	res, err := client.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Request.URL.Scheme != "https" {
		return fmt.Errorf("微软下载失败 %s", res.Status)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(res.Body, (32<<20)+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = verify(path, hash); err != nil {
		return err
	}
	return trust(path)
}

func prepare(stage string) error {
	work, err := os.MkdirTemp("", "GalCompat-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	vc := filepath.Join(work, "vc.exe")
	if err = fetch(vcURL, vc, vcHash); err != nil {
		return err
	}
	if err = fetch(sxsURL, filepath.Join(stage, sxs), hashes[sxs]); err != nil {
		return err
	}
	// Only the pinned Microsoft package above has this embedded CAB layout.
	data, err := os.ReadFile(vc)
	if err != nil {
		return err
	}
	if len(data) < 38400+4435030 {
		return errors.New("运行库文件不完整")
	}
	if err = os.WriteFile(filepath.Join(work, "outer.cab"), data[38400:38400+4435030], 0600); err != nil {
		return err
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	expand := func(cab, filter string) error {
		cmd := exec.Command(filepath.Join(sys, "expand.exe"), cab, "-F:"+filter, ".")
		cmd.Dir = work
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if e := cmd.Run(); e != nil {
			return fmt.Errorf("解压 %s 失败 %w", cab, e)
		}
		return nil
	}
	if err = expand("outer.cab", "vc_red.cab"); err != nil {
		return err
	}
	const suffix = ".30729.6161.Microsoft_VC90_MFC_x86.QFE"
	if err = expand("vc_red.cab", "*"+suffix); err != nil {
		return err
	}
	if err = os.Mkdir(filepath.Join(stage, mfc), 0700); err != nil {
		return err
	}
	for name := range hashes {
		if name == sxs {
			continue
		}
		src := name
		if name == manifest {
			src = "manifest"
		}
		b, e := os.ReadFile(filepath.Join(work, src+suffix))
		if e != nil {
			return e
		}
		if name == manifest {
			b = bytes.TrimPrefix(b, []byte{239, 187, 191})
			b = bytes.Replace(b, []byte("9.0.30729.6161"), []byte("9.0.21022.8"), 1)
			b = append(b, 13, 10)
		}
		if e = os.WriteFile(filepath.Join(stage, mfc, name), b, 0600); e != nil {
			return e
		}
	}
	return nil
}
