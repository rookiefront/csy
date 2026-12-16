package toolbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/front-ck996/csy/utils/csy_jdk_util"
)

var errBusy = errors.New("已经有一个 JDK 正在安装，等它装完")

// jdkRoot 托管目录：默认「程序同目录/data/jdk」，可用 JAVA_INSTALL_ROOT 覆盖。
func jdkRoot() string {
	if v := strings.TrimSpace(envValue("JAVA_INSTALL_ROOT", "")); v != "" {
		return v
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "data", "jdk")
	}
	return filepath.Join("data", "jdk")
}

func jdkManager() *csy_jdk_util.Manager {
	return &csy_jdk_util.Manager{
		Root:   jdkRoot(),
		Env:    envValue,
		Client: proxyClientFor("java"),
		Progress: func(done, total int64) {
			javaMu.Lock()
			javaState.DoneBytes = done
			javaState.TotalBytes = total
			javaMu.Unlock()
		},
	}
}

type javaInstall struct {
	Running    bool   `json:"running"`
	Done       bool   `json:"done"`
	Error      string `json:"error"`
	URL        string `json:"url"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	DoneBytes  int64  `json:"doneBytes"`
	TotalBytes int64  `json:"totalBytes"`
	JDK        struct {
		Name    string `json:"name"`
		Home    string `json:"home"`
		Version string `json:"version"`
		Source  string `json:"source"`
	} `json:"jdk"`
}

var (
	javaMu    sync.Mutex
	javaState javaInstall
)

func javaSnapshot() javaInstall {
	javaMu.Lock()
	defer javaMu.Unlock()
	return javaState
}

func startJavaInstall(url string) error {
	javaMu.Lock()
	if javaState.Running {
		javaMu.Unlock()
		return errBusy
	}
	javaState = javaInstall{Running: true, URL: url, StartedAt: time.Now().Format("2006-01-02 15:04:05")}
	javaMu.Unlock()

	go func() {
		jdk, err := jdkManager().InstallFromURL(url)
		javaMu.Lock()
		defer javaMu.Unlock()
		javaState.Running = false
		javaState.Done = true
		javaState.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		if err != nil {
			javaState.Error = err.Error()
			return
		}
		javaState.JDK.Name = jdk.Name
		javaState.JDK.Home = jdk.Home
		javaState.JDK.Version = jdk.Version
		javaState.JDK.Source = jdk.Source
	}()
	return nil
}

// useJDK 切换 JDK：写项目环境变量 JAVA_HOME，并把 bin 放到 PATH 最前面。
func useJDK(home string) (map[string]string, []string, error) {
	env, bin, err := csy_jdk_util.Use(home)
	if err != nil {
		return nil, nil, err
	}
	if err := saveEnvVar("JAVA_HOME", env["JAVA_HOME"], "开发环境页切换 JDK"); err != nil {
		return nil, nil, err
	}
	vars, _ := envMap()
	current, exists := vars["PATH"]
	if !exists {
		current = os.Getenv("PATH")
	}
	added := false
	if !strings.Contains(strings.ToLower(current), strings.ToLower(strings.TrimSpace(bin))) {
		if strings.TrimSpace(current) == "" {
			current = bin
		} else {
			current = bin + ";" + current
		}
		added = true
		if err := saveEnvVar("PATH", current, "开发环境页切换 JDK 时加入 bin"); err != nil {
			return nil, nil, err
		}
	}
	warnings := []string{}
	if !added {
		warnings = append(warnings, "PATH 里已经有这个 bin 目录")
	}
	return env, warnings, nil
}
