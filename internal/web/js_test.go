package web

import (
	"bytes"
	"io/fs"
	"os/exec"
	"regexp"
	"testing"
)

func TestLogicJS(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	if out, err := exec.Command(node, "--test", "jstest/logic.test.mjs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// unsafe finds ways for data to become markup or code.
var unsafe = regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\b|new Function|\bstyle=|\son\w+=|https?://`)

func TestStaticHasNoUnsafeDOM(t *testing.T) {
	err := fs.WalkDir(staticFiles, "static", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := staticFiles.ReadFile(p)
		for _, m := range unsafe.FindAll(bytes.ReplaceAll(b, []byte(`xmlns="http://www.w3.org/2000/svg"`), nil), -1) {
			t.Errorf("%s: %q", p, m)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
