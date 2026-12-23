package main

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

func clean(s string) string {
	if !utf8.ValidString(s) {
		return ""
	}
	title := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)), " ")
	t := []rune(title)
	if len(t) > 240 {
		return string(t[:240])
	}
	return title
}

// Only inspect the PalmDB record zero, never the book text.
func mobi(r io.ReaderAt) string {
	var h [90]byte
	if _, err := r.ReadAt(h[:], 0); err != nil {
		return ""
	}
	u := func(b []byte) int64 { return int64(binary.BigEndian.Uint32(b)) }
	off, end := u(h[78:]), u(h[86:])
	if off < 90 || end-off < 100 || end-off > 1024*1024 {
		return ""
	}
	b := make([]byte, end-off)
	if _, err := r.ReadAt(b, off); err != nil || string(b[16:20]) != "MOBI" {
		return ""
	}
	limit := int64(len(b))
	pos := 16 + u(b[20:])
	if pos+12 <= limit && string(b[pos:pos+4]) == "EXTH" {
		n := u(b[pos+8:])
		pos += 12
		for ; n > 0 && pos+8 <= limit; n-- {
			size := u(b[pos+4:])
			if size < 8 || pos+size > limit {
				break
			}
			if u(b[pos:]) == 503 {
				if s := clean(string(b[pos+8 : pos+size])); s != "" {
					return s
				}
			}
			pos += size
		}
	}
	start, size := u(b[84:]), u(b[88:])
	if start > 0 && start+size <= limit {
		return clean(string(b[start : start+size]))
	}
	return ""
}
func fileTitle(p string) string {
	name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	if i := strings.LastIndexByte(name, '_'); i >= 0 {
		id := name[i+1:]
		if len(id) == 32 || len(id) == 10 {
			if strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcdef") == "" {
				name = name[:i]
			}
		}
	}
	if len(name) >= 24 && strings.Trim(name, "0123456789ABCDEFabcdef-") == "" {
		return ""
	}
	return clean(name)
}
func bookTitle(fallback string) string {
	paths := map[string]bool{}
	for _, proc := range []string{"webreader", "kfxreader", "kfxview", "pdfreader"} {
		for _, id := range strings.Fields(command("pidof", proc)) {
			fds, _ := filepath.Glob("/proc/" + id + "/fd/*")
			for _, fd := range fds {
				path, err := os.Readlink(fd)
				if err != nil || !strings.HasPrefix(path, "/mnt/us/documents/") || strings.Contains(path, ".sdr/") || strings.Contains(path, "/dictionaries/") {
					continue
				}
				switch strings.ToLower(filepath.Ext(path)) {
				case ".mobi", ".azw", ".azw1", ".azw3", ".azw8", ".kfx", ".pdf", ".prc", ".txt":
					paths[path] = true
				}
			}
		}
	}
	if len(paths) == 1 {
		for path := range paths {
			if f, err := os.Open(path); err == nil {
				s := mobi(f)
				f.Close()
				if s != "" {
					return s
				}
			}
			if s := fileTitle(path); s != "" {
				return s
			}
		}
	}
	return fallback
}
