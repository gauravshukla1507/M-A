package api

import (
	"archive/zip"
	"bytes"
)

// newZip returns an add(name, data) function; the archive is finalised when the
// returned function is garbage... instead we close on each add for simplicity.
func newZip(buf *bytes.Buffer) func(name string, b []byte) {
	files := map[string][]byte{}
	order := []string{}
	return func(name string, b []byte) {
		files[name] = b
		order = append(order, name)
		buf.Reset()
		zw := zip.NewWriter(buf)
		for _, n := range order {
			w, _ := zw.Create(n)
			_, _ = w.Write(files[n])
		}
		_ = zw.Close()
	}
}
