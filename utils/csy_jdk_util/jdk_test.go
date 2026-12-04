package csy_jdk_util

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeJDKZip(t *testing.T, zipPath, root string, version string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()

	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	add(root+"/bin/java.exe", "fake")
	add(root+"/release", "JAVA_VERSION=\""+version+"\"\n")
}

func TestInstallFromFileAndList(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "jdk.zip")
	writeJDKZip(t, zipPath, "jdk-21.0.5+11", "21.0.5")

	m := &Manager{Root: filepath.Join(dir, "managed"), Env: func(string, string) string { return "" }}
	jdk, err := m.InstallFromFile(zipPath)
	if err != nil {
		t.Fatalf("安装失败：%v", err)
	}
	if jdk.Version != "21.0.5" {
		t.Fatalf("版本识别不对：%q", jdk.Version)
	}
	if !isJDKHome(jdk.Home) {
		t.Fatalf("装完不是 JDK 目录：%s", jdk.Home)
	}

	env, bin, err := Use(jdk.Home)
	if err != nil || env["JAVA_HOME"] != jdk.Home || bin != filepath.Join(jdk.Home, "bin") {
		t.Fatalf("切换结果不对：%v %v %v", env, bin, err)
	}

	list := m.List()
	managed := make([]JDK, 0, 1)
	for _, item := range list {
		if item.Source == "managed" {
			managed = append(managed, item)
		}
	}
	if len(managed) != 1 || managed[0].Version != "21.0.5" {
		t.Fatalf("托管列表不对：%+v（全部：%+v）", managed, list)
	}
}

func TestUseRejectsBadHome(t *testing.T) {
	if _, _, err := Use(t.TempDir()); err == nil {
		t.Fatal("不是 JDK 目录应该报错")
	}
}

func TestSafeJoinBlocksTraversal(t *testing.T) {
	if _, err := safeJoin(t.TempDir(), "../evil"); err == nil {
		t.Fatal("越界路径应该被拒")
	}
}