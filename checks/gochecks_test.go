package main

import (
	"strings"
	"testing"
)

func newChapter(t *testing.T, files map[string]string) Chapter {
	t.Helper()
	root := t.TempDir()
	for path, content := range files {
		writeFile(t, root, path, content)
	}
	return Chapter{Name: "01-test", Dir: root, HasCode: true}
}

func TestCheckGoModRejectsDependencies(t *testing.T) {
	ok := newChapter(t, map[string]string{"go.mod": validGoMod})
	if got := CheckGoMod(ok); len(got) != 0 {
		t.Errorf("valid go.mod reported %v", got)
	}

	withRequire := newChapter(t, map[string]string{"go.mod": validGoMod + "require example.com/x v1.0.0\n"})
	got := CheckGoMod(withRequire)
	if len(got) != 1 || !strings.Contains(got[0], "go.mod") {
		t.Errorf("require line reported %v, want one problem mentioning go.mod", got)
	}

	otherModule := newChapter(t, map[string]string{"go.mod": "module other\n\ngo 1.23\n"})
	if got := CheckGoMod(otherModule); len(got) != 1 {
		t.Errorf("module other reported %v, want one problem", got)
	}
}

func TestCheckGofmtListsUnformattedFiles(t *testing.T) {
	bad := newChapter(t, map[string]string{
		"go.mod": validGoMod,
		"a.go":   "package a\n\nfunc F() {\n    println(1)\n}\n",
	})
	got := CheckGofmt(bad)
	if len(got) != 1 || !strings.Contains(got[0], "a.go") {
		t.Errorf("unformatted file reported %v, want one problem mentioning a.go", got)
	}

	good := newChapter(t, map[string]string{
		"go.mod": validGoMod,
		"a.go":   "package a\n\nfunc F() {\n\tprintln(1)\n}\n",
	})
	if got := CheckGofmt(good); len(got) != 0 {
		t.Errorf("formatted file reported %v", got)
	}
}

func TestCheckVetAndRunTestsReportFailures(t *testing.T) {
	vetBad := newChapter(t, map[string]string{
		"go.mod": validGoMod,
		"a.go":   "package a\n\nimport \"fmt\"\n\nfunc F() {\n\tfmt.Printf(\"%d\", \"x\")\n}\n",
	})
	if got := CheckVet(vetBad); len(got) == 0 {
		t.Error("vet failure not reported")
	}

	testBad := newChapter(t, map[string]string{
		"go.mod":    validGoMod,
		"a.go":      "package a\n",
		"a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestAlwaysFails(t *testing.T) {\n\tt.Fatal(\"boom\")\n}\n",
	})
	got := RunTests(testBad)
	if len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), "TestAlwaysFails") {
		t.Errorf("failing test reported %v, want output naming TestAlwaysFails", got)
	}
}
