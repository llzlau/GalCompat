package main

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

// Read small, bounded ranges only. Never map a game as executable code.
type dependency struct {
	name  string
	delay bool
}
type peInfo struct {
	arch             string
	managed, partial bool
	imports          []dependency
	assemblies       []string
}

var word = binary.LittleEndian.Uint16
var dword = binary.LittleEndian.Uint32

func readPE(path string) peInfo {
	f, e := os.Open(path)
	if e != nil {
		return peInfo{}
	}
	defer f.Close()
	return parseImage(f)
}

func parseImage(f io.ReaderAt) peInfo {
	var p peInfo
	read := func(off int64, n int) []byte {
		b := make([]byte, n)
		if _, e := f.ReadAt(b, off); e != nil {
			return nil
		}
		return b
	}
	dos := read(0, 64)
	if dos == nil || string(dos[:2]) != "MZ" {
		return p
	}
	off := int64(dword(dos[60:]))
	hdr := read(off, 24)
	if hdr == nil || dword(hdr) != 0x4550 {
		return p
	}
	n, size := int(word(hdr[6:])), int(word(hdr[20:]))
	if n < 1 || n > 96 || size < 96 || size > 4096 {
		return p
	}
	opt := read(off+24, size)
	sections := read(off+24+int64(size), 40*n)
	if opt == nil || sections == nil {
		return p
	}
	base := 96
	switch {
	case word(hdr[4:]) == 0x14c && word(opt) == 0x10b:
		p.arch = "x86"
	case word(hdr[4:]) == 0x8664 && word(opt) == 0x20b && size >= 112:
		p.arch = "x64"
		base = 112
	default:
		return p
	}
	at := func(addr uint64, count int) []byte {
		for s := sections; len(s) > 0; s = s[40:] {
			start := uint64(dword(s[12:]))
			if addr >= start && addr-start+uint64(count) <= uint64(dword(s[16:])) {
				return read(int64(dword(s[20:]))+int64(addr-start), count)
			}
		}
		return nil
	}
	directory := func(i int) (uint64, int) {
		j := base + 8*i
		if dword(opt[base-4:]) <= uint32(i) || j+8 > size {
			return 0, 0
		}
		return uint64(dword(opt[j:])), int(dword(opt[j+4:]))
	}
	clr, _ := directory(14)
	p.managed = clr != 0
	for _, table := range []struct{ index, stride, field int }{{1, 20, 12}, {13, 32, 4}} {
		addr, _ := directory(table.index)
		if addr == 0 {
			continue
		}
		for i := 0; ; i++ {
			if i >= 256 {
				p.partial = true
				break
			}
			b := at(addr+uint64(i*table.stride), table.stride)
			if b == nil {
				p.partial = true
				break
			}
			r := uint64(dword(b[table.field:]))
			if r == 0 {
				break
			}
			delay := table.index == 13
			if delay && dword(b)&1 == 0 {
				if base != 96 {
					p.partial = true
					continue
				}
				r -= uint64(dword(opt[28:]))
				if r > 0xffffffff {
					p.partial = true
					continue
				}
			}
			var name []byte
			for len(name) < 256 {
				chunk := at(r+uint64(len(name)), 32)
				if chunk == nil {
					chunk = at(r+uint64(len(name)), 1)
				}
				if chunk == nil {
					p.partial = true
					break
				}
				if k := bytes.IndexByte(chunk, 0); k >= 0 {
					name = append(name, chunk[:k]...)
					p.imports = append(p.imports, dependency{strings.ToLower(string(name)), delay})
					break
				}
				name = append(name, chunk...)
			}
			if len(name) >= 256 {
				p.partial = true
			}
		}
	}
	// RT_MANIFEST (24), first name and language.
	root, limit := directory(2)
	if root != 0 {
		var pos uint32
		for level := 0; level < 3; level++ {
			dir := at(root+uint64(pos), 16)
			if dir == nil || int(pos)+16 > limit {
				p.partial = true
				break
			}
			count := int(word(dir[12:])) + int(word(dir[14:]))
			if count < 1 || count > 4096 {
				p.partial = true
				break
			}
			entries := at(root+uint64(pos)+16, 8*count)
			if entries == nil {
				p.partial = true
				break
			}
			if level == 0 {
				for len(entries) > 0 && dword(entries) != 24 {
					entries = entries[8:]
				}
				if len(entries) == 0 {
					break
				}
			}
			val := dword(entries[4:])
			pos = val & 0x7fffffff
			if (val>>31 == 1) != (level < 2) {
				p.partial = true
				break
			}
			if level == 2 {
				data := at(root+uint64(pos), 16)
				if data == nil || dword(data[4:]) > 256<<10 {
					p.partial = true
					break
				}
				p.manifest(at(uint64(dword(data)), int(dword(data[4:]))))
			}
		}
	}
	return p
}

func (p *peInfo) manifest(b []byte) {
	if len(b) >= 2 && (word(b) == 0xfeff || word(b) == 60) {
		var u []uint16
		for len(b) >= 2 {
			u = append(u, word(b))
			b = b[2:]
		}
		b = []byte(string(utf16.Decode(u)))
	}
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimSpace(bytes.TrimRight(b, "\x00"))))
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	var depth int
	seen := false
	for {
		t, e := dec.Token()
		if e != nil {
			if e != io.EOF || depth != 0 || !seen {
				p.partial = true
			}
			return
		}
		switch el := t.(type) {
		case xml.EndElement:
			depth--
		case xml.StartElement:
			seen = true
			depth++
			if el.Name.Local != "assemblyIdentity" {
				continue
			}
			var name, v string
			for _, a := range el.Attr {
				switch a.Name.Local {
				case "name":
					name = a.Value
				case "version":
					v = a.Value
				}
			}
			if strings.HasPrefix(strings.ToLower(name), "microsoft.vc") && len(name)+len(v) < 100 && len(p.assemblies) < 16 {
				p.assemblies = append(p.assemblies, name+" "+v)
			}
		}
	}
}
