package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Match content, not the names chosen by different distributors.
// Only read files with a known size in the game directory itself.
type sample struct {
	size int64
	hash string
	role string
}

var minoriSamples = []sample{
	{2286080, "1f0ba30023c980213a78d50fc48aa0a7b25ae83ea9739ef75f078be74398eef2", "yorino"},
	{2286080, "2a245a45bf8783657540fdedf2765e3de5bf656aacfc96dd277d58a0308549da", "yorino"},
	{2278400, "f339ffbcdfc9422198d5d00ab754bc8eb8b83bf87f0de95626b58335470697b2", "yorinoJP"},
	{1983488, "f46d6ceebb7208c7513265be73c9709fdb0de4fa5bd11dd25eddf85e40d45d01", "eve"},
	{1983488, "fa20e3147065b53f4067e41389961a5e37fabd7a0ee8a143f3418c19a31af669", "fengdi"},
	{1990656, "1715079c77f19bb3693a11a3dfa83fea36d16740bf08941b2e7e08384f25ab23", "kamikaze"},
	{406528, "717b227ea6b182912524e2f2340e3f721f9fcb75635a84f281f398732832df18", "loader"},
	{110080, "439513064fd77b6b9dae7cf4d40f11cda32cf11ddf5c0d0619c93b2171323d94", "loader"},
	{96256, "b4770fa3d5b418f07dc5afd9455770248bf9a3fbb9df65d4c354cccbd8d6d31a", "fixed"},
	{95744, "041a003e90ef45ea2f4b8ed3e9c9883c55f9cf80e4c152c9fcc5335967cc993a", "original"},
	{76288, "06fe865fd11d30e6f9b07f3b60b7ebe42f7d93012fa15b4306e5d73519c8e30f", "eveDLL"},
	{85504, "c6e91dc689dc4aef8b9b59b3ca430680819d205e6e4b39410cff676e03724580", "font"},
	{85504, "f2b384c57f4f155e2985659a660d5ded2621fa0a393957a894c1388f588ac0fa", "font"},
}

func identify(path string, samples []sample) string {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil || !info.Mode().IsRegular() {
		return "unreadable"
	}
	var hash string
	for _, s := range samples {
		if s.size != info.Size() {
			continue
		}
		if hash == "" {
			data, err := os.ReadFile(path)
			if err != nil {
				return "unreadable"
			}
			hash = fmt.Sprintf("%x", sha256.Sum256(data))
		}
		if hash == s.hash {
			return s.role
		}
	}
	return "unknown"
}

// Only request value queries in the 32-bit registry view. Never read serial data.
func eveRegistry(dir string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\minori\12eve`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err == registry.ErrNotExist {
		return "未找到安装记录"
	}
	if err != nil {
		return "无法读取安装记录"
	}
	defer k.Close()
	path, _, err := k.GetStringValue("InstallDir")
	if err != nil || path == "" {
		return "安装路径缺失或无法读取"
	}
	if !strings.EqualFold(filepath.Clean(path), filepath.Clean(dir)) {
		return "登记的安装路径与当前目录不一致"
	}
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return "安装路径匹配，其他字段无法检查"
	}
	var key, serial bool
	for _, n := range names {
		key = key || strings.EqualFold(n, "InstallKeyCode")
		serial = serial || strings.EqualFold(n, "SerialCode")
	}
	if !key || !serial {
		return "安装路径匹配，但安装字段不全"
	}
	return "安装路径匹配，安装字段齐全"
}

func minoriFiles(dir string, samples []sample) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for _, f := range entries {
		if !strings.EqualFold(filepath.Ext(f.Name()), ".exe") {
			continue
		}
		role := identify(filepath.Join(dir, f.Name()), samples)
		if found[role] == "" {
			found[role] = f.Name()
		}
	}
	return found, nil
}

func describe(dir string, samples []sample, registryStatus func(string) string, found map[string]string) string {
	yorino := found["yorino"] != "" || found["yorinoJP"] != ""
	eve := found["eve"] != "" || found["fengdi"] != "" || found["kamikaze"] != ""
	if !yorino && !eve {
		return ""
	}
	if yorino && eve {
		return "同一目录里发现两款游戏，请分开放置后再检测。"
	}
	file := func(n string) string { return identify(filepath.Join(dir, n), samples) }
	patch := file("MinoriPatch.dll")
	var lines []string
	if yorino {
		lines = append(lines, "《永不落幕的前奏诗》")
		if found["yorino"] == "" {
			lines = append(lines, "未识别到神风 V1.01 汉化入口")
		} else {
			lines = append(lines, "神风 V1.01   "+found["yorino"])
			switch patch {
			case "fixed":
				lines = append(lines, "已匹配 Win10 防乱码补丁，无需重复替换。")
			case "original":
				lines = append(lines, "当前是原版汉化 DLL，已知防乱码补丁未安装。")
			case "":
				lines = append(lines, "缺少 MinoriPatch.dll，请检查汉化包是否完整。")
			default:
				lines = append(lines, "MinoriPatch.dll 版本未确认，请勿直接覆盖。")
			}
		}
	} else {
		lines = append(lines, "《12月的夏娃》")
		if found["fengdi"] != "" {
			lines = append(lines, "", "枫笛 V1.51   "+found["fengdi"], "注册表  "+registryStatus(dir))
		}
		if found["kamikaze"] != "" {
			lines = append(lines, "", "神风 V1.0   "+found["kamikaze"])
			switch patch {
			case "eveDLL":
				lines = append(lines, "MinoriPatch.dll 匹配神风版")
			case "":
				lines = append(lines, "缺少 MinoriPatch.dll")
			default:
				lines = append(lines, "MinoriPatch.dll 版本未确认")
			}
			if found["loader"] != "" {
				lines = append(lines, "Win10 启动器   "+found["loader"])
				switch file("minori_win10_fix.dll") {
				case "font":
					lines = append(lines, "字体补丁已识别")
				case "":
					lines = append(lines, "缺少 minori_win10_fix.dll")
				default:
					lines = append(lines, "字体补丁版本未确认")
				}
				switch file("12eve_chs.exe") {
				case "":
					lines = append(lines, "启动器找不到 12eve_chs.exe。先检查神风版主程序是否被改名。")
				case "kamikaze":
					lines = append(lines, "启动器目标匹配神风版")
				case "fengdi":
					lines = append(lines, "12eve_chs.exe 是枫笛版，不能当神风版启动目标。")
				default:
					lines = append(lines, "12eve_chs.exe 版本未确认。")
				}
			} else {
				lines = append(lines, "未识别到配套 Win10 启动器。请核对神风补丁包。")
			}
		} else if found["fengdi"] == "" {
			lines = append(lines, "未识别到支持的汉化入口。")
		}
	}
	return strings.Join(lines, "\n")
}
