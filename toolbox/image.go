package toolbox

import (
	"errors"
	"sync"
	"time"

	"github.com/front-ck996/csy/utils/csy_android_util"
)

var errImageBusy = errors.New("已经有一个系统镜像在下载，等它装完")

// 系统镜像下载任务（同一时间只跑一个）
type imageJobStatus struct {
	Running    bool   `json:"running"`
	Done       bool   `json:"done"`
	Error      string `json:"error"`
	API        int    `json:"api"`
	Tag        string `json:"tag"`
	ABI        string `json:"abi"`
	Image      string `json:"image"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
	Log        string `json:"log"`
}

var (
	imageJobMu sync.Mutex
	imageJob   imageJobStatus
)

func imageJobSnapshot() imageJobStatus {
	imageJobMu.Lock()
	defer imageJobMu.Unlock()
	return imageJob
}

// startImageInstall 后台下载系统镜像，装完才能创建对应版本的 AVD。
func startImageInstall(api int, tag, abi string) error {
	tag = defaultIfEmpty(tag, "google_apis")
	abi = defaultIfEmpty(abi, csy_android_util.DefaultABI())

	imageJobMu.Lock()
	if imageJob.Running {
		imageJobMu.Unlock()
		return errImageBusy
	}
	imageJob = imageJobStatus{
		Running:   true,
		API:       api,
		Tag:       tag,
		ABI:       abi,
		Image:     csy_android_util.SystemImage(api, tag, abi),
		StartedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	imageJobMu.Unlock()

	go func() {
		out, err := androidResolver().InstallSystemImage(api, tag, abi)
		imageJobMu.Lock()
		defer imageJobMu.Unlock()
		imageJob.Running = false
		imageJob.Done = true
		imageJob.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		imageJob.Log = out
		if err != nil {
			imageJob.Error = err.Error()
		}
	}()
	return nil
}

func defaultIfEmpty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
