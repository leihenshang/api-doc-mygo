package main

import (
	"bytes"
	"os"
	"testing"
	"unicode/utf8"
)

// Windows PowerShell 5.1 reads a script without a BOM as the system ANSI code
// page. The Chinese messages then swallow quotes and the whole file fails with
// ParserError before the first line runs. Keep the BOM and CRLF in the repo so
// `git checkout` on Windows produces a runnable script.
func TestWindowsBuildScriptEncoding(t *testing.T) {
	b, err := os.ReadFile("scripts/build-windows.ps1")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) {
		t.Error("scripts/build-windows.ps1 must start with a UTF-8 BOM")
	}
	if !utf8.Valid(b[3:]) {
		t.Error("scripts/build-windows.ps1 is not valid UTF-8")
	}
	if n := bytes.Count(b, []byte("\n")) - bytes.Count(b, []byte("\r\n")); n > 0 {
		t.Errorf("%d bare LF line endings; write CRLF for Windows PowerShell", n)
	}
}
