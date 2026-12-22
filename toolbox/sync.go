package toolbox

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/front-ck996/csy/define_api"
	"github.com/front-ck996/csy/utils/csy_remote_sync_util"
	"github.com/gin-gonic/gin"
)

// 远程同步：远端主机配置存 kv，页面上点「开始同步」跑后台任务，
// 进度由 /sync/status 轮询。真正的增量逻辑在 csy_remote_sync_util。
const syncHostsKey = "toolbox.sync.hosts"

// SyncHost 一台远端机器。密码 / 私钥口令存 kv，读取接口只返回「有没有」。
type SyncHost struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user"`
	Password    string `json:"password,omitempty"`
	PrivateKey  string `json:"privateKey"`
	Passphrase  string `json:"passphrase,omitempty"`
	KnownHosts  string `json:"knownHosts"`
	TimeoutSec  int    `json:"timeoutSec"`
	Remark      string `json:"remark"`
	HasPassword bool   `json:"hasPassword,omitempty"`
	HasKey      bool   `json:"hasKey,omitempty"`
}

func (h SyncHost) config() csy_remote_sync_util.Config {
	return csy_remote_sync_util.Config{
		Name:       h.Name,
		Host:       h.Host,
		Port:       h.Port,
		User:       h.User,
		Password:   h.Password,
		PrivateKey: h.PrivateKey,
		Passphrase: h.Passphrase,
		KnownHosts: h.KnownHosts,
		TimeoutSec: h.TimeoutSec,
	}
}

func loadSyncHosts() []SyncHost {
	list := make([]SyncHost, 0, 8)
	raw, ok, err := kv.Get(syncHostsKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return list
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []SyncHost{}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

func saveSyncHosts(list []SyncHost) error {
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return kv.Set(syncHostsKey, string(raw))
}

func findSyncHost(name string) (SyncHost, bool) {
	name = strings.TrimSpace(name)
	for _, h := range loadSyncHosts() {
		if h.Name == name {
			return h, true
		}
	}
	return SyncHost{}, false
}

// publicSyncHosts 给页面看的列表：不返回密码 / 口令原文。
func publicSyncHosts() []SyncHost {
	list := loadSyncHosts()
	out := make([]SyncHost, 0, len(list))
	for _, h := range list {
		h.HasPassword = h.Password != ""
		h.HasKey = strings.TrimSpace(h.PrivateKey) != ""
		h.Password = ""
		h.Passphrase = ""
		out = append(out, h)
	}
	return out
}

// 同步任务（目录 + 方向 + 选项）存 kv：一次配好多条，页面上点「开始」就能再跑，
// 关掉面板 / 重启服务都还在。
const syncJobsKey = "toolbox.sync.jobs"

// SyncJob 一条常用的同步任务。
type SyncJob struct {
	Name        string   `json:"name"`
	Host        string   `json:"host"`
	Direction   string   `json:"direction"`
	Mode        string   `json:"mode"` // once（默认）/ realtime
	LocalDir    string   `json:"localDir"`
	RemoteDir   string   `json:"remoteDir"`
	Ignore      []string `json:"ignore"`
	Delete      bool     `json:"delete"`
	Force       bool     `json:"force"`
	DryRun      bool     `json:"dryRun"`
	Concurrency int      `json:"concurrency"`
	PollSec     int      `json:"pollSec"`
	LastRunAt   string   `json:"lastRunAt"` // 上次开始跑的时间
	LastState   string   `json:"lastState"` // 上次结束时的状态
	LastError   string   `json:"lastError"` // 上次失败的原因
}

// request 把任务转成一次运行参数。
func (j SyncJob) request() syncRequest {
	return syncRequest{
		Name:        j.Name,
		Host:        j.Host,
		Direction:   j.Direction,
		Mode:        j.Mode,
		LocalDir:    j.LocalDir,
		RemoteDir:   j.RemoteDir,
		Ignore:      append([]string{}, j.Ignore...),
		Delete:      j.Delete,
		Force:       j.Force,
		DryRun:      j.DryRun,
		Concurrency: j.Concurrency,
		PollSec:     j.PollSec,
	}
}

// normalizeSyncDirectionMode 统一方向和同步方式，兼容老配置里的 direction=watch（实时双向）。
func normalizeSyncDirectionMode(direction, mode string) (string, string) {
	direction = strings.ToLower(strings.TrimSpace(direction))
	mode = strings.ToLower(strings.TrimSpace(mode))
	if direction == "watch" {
		direction = "both"
		mode = "realtime"
	}
	if direction == "" {
		direction = "push"
	}
	if mode == "" {
		mode = "once"
	}
	return direction, mode
}

func normalizeSyncJob(job *SyncJob) {
	job.Direction, job.Mode = normalizeSyncDirectionMode(job.Direction, job.Mode)
	if job.Mode == "realtime" {
		job.DryRun = false
	}
}

func loadSyncJobs() []SyncJob {
	list := make([]SyncJob, 0, 8)
	raw, ok, err := kv.Get(syncJobsKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return list
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []SyncJob{}
	}
	for i := range list {
		normalizeSyncJob(&list[i])
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

func saveSyncJobs(list []SyncJob) error {
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return kv.Set(syncJobsKey, string(raw))
}

func findSyncJob(name string) (SyncJob, bool) {
	name = strings.TrimSpace(name)
	for _, j := range loadSyncJobs() {
		if j.Name == name {
			return j, true
		}
	}
	return SyncJob{}, false
}

// upsertSyncJob 新增或覆盖一条任务。
func upsertSyncJob(job SyncJob) error {
	list := loadSyncJobs()
	replaced := false
	for i := range list {
		if list[i].Name == job.Name {
			list[i] = job
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, job)
	}
	return saveSyncJobs(list)
}

// recordJobResult 把一次运行的结果记到任务上（任务名空就忽略）。
func recordJobResult(name, state, errText string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	job, ok := findSyncJob(name)
	if !ok {
		return
	}
	job.LastState = state
	job.LastError = errText
	job.LastRunAt = time.Now().Format("2006-01-02 15:04:05")
	_ = upsertSyncJob(job)
}

// syncStatus 一次同步任务的进度快照。
type syncStatus struct {
	Running    bool     `json:"running"`
	State      string   `json:"state"` // idle / scanning / syncing / deleting / done / canceled / error
	Name       string   `json:"name"`  // 任务名（常用任务来的才有）
	Host       string   `json:"host"`
	Direction  string   `json:"direction"` // push / pull / both
	Mode       string   `json:"mode"`      // once / realtime
	LocalDir   string   `json:"localDir"`
	RemoteDir  string   `json:"remoteDir"`
	DryRun     bool     `json:"dryRun"`
	Phase      string   `json:"phase"`
	Path       string   `json:"path"`
	Index      int      `json:"index"`
	Total      int      `json:"total"`
	Bytes      int64    `json:"bytes"`
	TotalBytes int64    `json:"totalBytes"`
	Uploaded   int      `json:"uploaded"`
	Downloaded int      `json:"downloaded"`
	Skipped    int      `json:"skipped"`
	Passes     int      `json:"passes"`    // 实时同步跑了几轮
	LastPass   string   `json:"lastPass"`  // 实时同步最近一轮完成时间
	Transport  string   `json:"transport"` // sftp / sftp-exec / ssh-exec
	Deleted    int      `json:"deleted"`
	Failed     string   `json:"error"`
	StartedAt  string   `json:"startedAt"`
	FinishedAt string   `json:"finishedAt"`
	Log        []string `json:"log"`
	Files      []string `json:"files"` // 这次动过的文件（最多 100 条）
}

var syncJob = struct {
	sync.Mutex
	status   syncStatus
	stop     chan struct{}
	stopping bool
}{
	status: syncStatus{State: "idle", Log: []string{}, Files: []string{}},
}

func syncSnapshot() syncStatus {
	syncJob.Lock()
	defer syncJob.Unlock()
	out := syncJob.status
	out.Log = append([]string{}, out.Log...)
	out.Files = append([]string{}, out.Files...)
	return out
}

// updateSync 改状态并顺便写日志（调用方不持锁）。
func updateSync(apply func(*syncStatus)) {
	syncJob.Lock()
	defer syncJob.Unlock()
	apply(&syncJob.status)
}

func logSync(format string, args ...any) {
	line := time.Now().Format("15:04:05") + " " + fmt.Sprintf(format, args...)
	syncJob.Lock()
	defer syncJob.Unlock()
	syncJob.status.Log = append(syncJob.status.Log, line)
	if len(syncJob.status.Log) > 200 {
		syncJob.status.Log = syncJob.status.Log[len(syncJob.status.Log)-200:]
	}
}

type syncRequest struct {
	Name        string   `json:"name"` // 任务名：从「常用任务」列表点开始时传名字
	Host        string   `json:"host"`
	Direction   string   `json:"direction"` // push（默认）/ pull / both
	Mode        string   `json:"mode"`      // once（默认）/ realtime
	LocalDir    string   `json:"localDir"`
	RemoteDir   string   `json:"remoteDir"`
	Ignore      []string `json:"ignore"`
	Delete      bool     `json:"delete"`
	Force       bool     `json:"force"`
	DryRun      bool     `json:"dryRun"`
	Concurrency int      `json:"concurrency"`
	PollSec     int      `json:"pollSec"` // 实时同步：多久扫一次远端（秒）
}

func startSyncRun(req syncRequest) (syncStatus, error) {
	req.Host = strings.TrimSpace(req.Host)
	req.LocalDir = strings.TrimSpace(req.LocalDir)
	req.RemoteDir = strings.TrimSpace(req.RemoteDir)
	req.Direction = strings.ToLower(strings.TrimSpace(req.Direction))
	req.Name = strings.TrimSpace(req.Name)

	// 只传了任务名（页面上「常用任务」点开始）：把存好的配置取出来
	if req.Name != "" {
		if job, ok := findSyncJob(req.Name); ok {
			stored := job.request()
			if req.Host == "" {
				req.Host = stored.Host
			}
			if req.Direction == "" {
				req.Direction = stored.Direction
			}
			if req.Mode == "" {
				req.Mode = stored.Mode
			}
			if req.LocalDir == "" {
				req.LocalDir = stored.LocalDir
			}
			if req.RemoteDir == "" {
				req.RemoteDir = stored.RemoteDir
			}
			if len(req.Ignore) == 0 {
				req.Ignore = stored.Ignore
			}
			if req.Concurrency == 0 {
				req.Concurrency = stored.Concurrency
			}
			if req.PollSec == 0 {
				req.PollSec = stored.PollSec
			}
			req.Delete = req.Delete || stored.Delete
			req.Force = req.Force || stored.Force
			req.DryRun = req.DryRun || stored.DryRun
		}
	}
	req.Direction, req.Mode = normalizeSyncDirectionMode(req.Direction, req.Mode)
	if req.Direction != "push" && req.Direction != "pull" && req.Direction != "both" {
		return syncStatus{}, fmt.Errorf("方向只能是 push、pull 或 both")
	}
	if req.Mode != "once" && req.Mode != "realtime" {
		return syncStatus{}, fmt.Errorf("同步方式只能是一次（once）或实时（realtime）")
	}
	if req.Mode == "realtime" {
		req.DryRun = false
		req.PollSec = watchPollSec(req)
	}
	if req.Host == "" {
		return syncStatus{}, fmt.Errorf("先选一台远端主机")
	}
	host, ok := findSyncHost(req.Host)
	if !ok {
		return syncStatus{}, fmt.Errorf("没有找到名为 %s 的远端主机", req.Host)
	}
	if req.LocalDir == "" {
		return syncStatus{}, fmt.Errorf("本地目录必填")
	}
	if req.RemoteDir == "" {
		return syncStatus{}, fmt.Errorf("远端目录必填")
	}

	// 从列表里点开始的任务：把状态先标成 running
	if job, ok := findSyncJob(req.Name); ok {
		job.LastState = "running"
		job.LastError = ""
		job.LastRunAt = time.Now().Format("2006-01-02 15:04:05")
		_ = upsertSyncJob(job)
	}

	syncJob.Lock()
	if syncJob.status.Running {
		syncJob.Unlock()
		return syncStatus{}, fmt.Errorf("已经有一个同步任务在跑，等它结束或先取消")
	}
	stop := make(chan struct{})
	syncJob.stop = stop
	syncJob.stopping = false
	syncJob.status = syncStatus{
		Running:   true,
		State:     "scanning",
		Name:      req.Name,
		Host:      host.Name,
		Direction: req.Direction,
		Mode:      req.Mode,
		LocalDir:  req.LocalDir,
		RemoteDir: req.RemoteDir,
		DryRun:    req.DryRun,
		Phase:     "scan",
		StartedAt: time.Now().Format("2006-01-02 15:04:05"),
		Log:       []string{},
		Files:     []string{},
	}
	if req.Mode == "realtime" {
		syncJob.status.State = "watching"
		syncJob.status.Phase = "watch"
	}
	status := syncJob.status
	syncJob.Unlock()

	if req.Mode == "realtime" {
		arrow := "↔"
		if req.Direction == "push" {
			arrow = "→"
		} else if req.Direction == "pull" {
			arrow = "←"
		}
		logSync("开始实时同步：%s %s %s（%s）", req.LocalDir, arrow, req.RemoteDir, host.Name)
		switch req.Direction {
		case "pull":
			logSync("按 %d 秒轮询远端，有新改动就拉回本地；一直跑到点「停止」", watchPollSec(req))
		case "push":
			logSync("本地改动马上推，按 %d 秒轮询兜底检查；一直跑到点「停止」", watchPollSec(req))
		default:
			logSync("本地改动马上推，远端按 %d 秒轮询拉；一直跑到点「停止」", watchPollSec(req))
		}
	} else {
		logSync("开始同步：%s → %s（%s，%s）", req.LocalDir, req.RemoteDir, host.Name, directionLabel(req.Direction))
	}
	if req.DryRun && req.Mode != "realtime" {
		logSync("DryRun：只统计，不会真的改文件")
	}
	if req.Mode == "once" && req.Direction == "both" {
		logSync("双向：两边缺的互补，同名按修改时间新的赢；「删除多余」和「强制重传」在双向里不生效")
	}

	go runSyncJob(req, host, stop)
	return status, nil
}

func runSyncJob(req syncRequest, host SyncHost, stop chan struct{}) {
	if req.Mode == "realtime" {
		runRealtimeJob(req, host, stop)
		return
	}
	opt := csy_remote_sync_util.Options{
		LocalDir:    req.LocalDir,
		RemoteDir:   req.RemoteDir,
		Ignore:      req.Ignore,
		Delete:      req.Delete,
		DryRun:      req.DryRun,
		Force:       req.Force,
		Concurrency: req.Concurrency,
		Cancel: func() bool {
			select {
			case <-stop:
				return true
			default:
				return false
			}
		},
		Progress: func(p csy_remote_sync_util.Progress) {
			updateSync(func(s *syncStatus) {
				s.Phase = p.Phase
				if p.Path != "" {
					s.Path = p.Path
				}
				if p.Total > 0 {
					s.Total = p.Total
				}
				if p.Index > 0 {
					s.Index = p.Index
				}
				if p.Bytes > 0 {
					s.Bytes = p.Bytes
				}
				if p.TotalBytes > 0 {
					s.TotalBytes = p.TotalBytes
				}
				switch p.Phase {
				case "upload", "download":
					s.State = "syncing"
				case "delete":
					s.State = "deleting"
				}
			})
		},
	}

	var (
		res csy_remote_sync_util.Result
		err error
	)
	switch req.Direction {
	case "pull":
		res, err = csy_remote_sync_util.Pull(host.config(), opt)
	case "both":
		// 双向不看 Delete / Force：单边存在按新增处理
		opt.Delete = false
		opt.Force = false
		res, err = csy_remote_sync_util.SyncBoth(host.config(), opt)
	default:
		res, err = csy_remote_sync_util.Sync(host.config(), opt)
	}

	finished := time.Now().Format("2006-01-02 15:04:05")
	updateSync(func(s *syncStatus) {
		s.Running = false
		s.FinishedAt = finished
		s.Index = len(res.Uploaded) + len(res.Downloaded)
		s.Bytes = res.Bytes
		s.Uploaded = len(res.Uploaded)
		s.Downloaded = len(res.Downloaded)
		s.Skipped = res.Skipped
		s.Deleted = len(res.Deleted)
		s.Transport = res.Transport
		if req.Direction == "pull" {
			s.Downloaded = len(res.Uploaded)
			s.Uploaded = 0
		}
		files := make([]string, 0, 100)
		for _, name := range res.Uploaded {
			if len(files) >= 100 {
				break
			}
			if req.Direction == "pull" {
				files = append(files, "拉取 "+name)
			} else {
				files = append(files, "上传 "+name)
			}
		}
		for _, name := range res.Downloaded {
			if len(files) >= 100 {
				break
			}
			files = append(files, "拉取 "+name)
		}
		for _, name := range res.Deleted {
			if len(files) >= 100 {
				break
			}
			files = append(files, "删除 "+name)
		}
		s.Files = files
		switch {
		case err == nil:
			s.State = "done"
			s.Phase = "done"
			s.Path = ""
		case err == csy_remote_sync_util.ErrCanceled:
			s.State = "canceled"
			s.Phase = "canceled"
			s.Path = ""
		default:
			s.State = "error"
			s.Failed = err.Error()
		}
	})
	switch {
	case err == nil:
		upCount, downCount := len(res.Uploaded), len(res.Downloaded)
		if req.Direction == "pull" {
			upCount, downCount = 0, len(res.Uploaded)
		}
		logSync("完成：上传 %d 个，下载 %d 个，跳过 %d 个，删除 %d 个，共 %s，用时 %s",
			upCount, downCount, res.Skipped, len(res.Deleted), humanBytes(res.Bytes), res.Elapsed)
		if res.Transport != "" && res.Transport != csy_remote_sync_util.TransportSFTP {
			logSync("传输方式：%s", transportLabel(res.Transport))
		}
	case err == csy_remote_sync_util.ErrCanceled:
		logSync("已取消（已经传完的不回滚）")
	default:
		logSync("失败：%v", err)
	}
	if req.Name != "" {
		s := syncSnapshot()
		recordJobResult(req.Name, s.State, s.Failed)
	}
}

// transportLabel 页面 / 日志里显示的传输方式。
func transportLabel(kind string) string {
	switch kind {
	case csy_remote_sync_util.TransportSFTP:
		return "SFTP 子系统"
	case csy_remote_sync_util.TransportSFTPExec:
		return "直接 exec sftp-server（sshd 的 sftp 子系统没开）"
	case csy_remote_sync_util.TransportSSHExec:
		return "SSH 命令直连（远端没有 sftp 服务，和 Xftp 自动用 SCP 一个道理）"
	default:
		return kind
	}
}

// directionLabel 页面上显示的方向文案。
func directionLabel(direction string) string {
	switch direction {
	case "pull":
		return "远端 → 本地"
	case "both":
		return "双向"
	case "watch":
		return "实时双向"
	default:
		return "本地 → 远端"
	}
}

// runRealtimeJob 实时双向同步：本地改动马上推（fsnotify），远端按间隔轮询拉。
// 一直跑到 stop 被关掉；出错只记日志，不退出。
func runRealtimeJob(req syncRequest, host SyncHost, stop chan struct{}) {
	poll := watchPollSec(req)
	opt := csy_remote_sync_util.Options{
		LocalDir:    req.LocalDir,
		RemoteDir:   req.RemoteDir,
		Ignore:      req.Ignore,
		Concurrency: req.Concurrency,
		Cancel: func() bool {
			select {
			case <-stop:
				return true
			default:
				return false
			}
		},
		Progress: func(p csy_remote_sync_util.Progress) {
			updateSync(func(s *syncStatus) {
				s.Phase = p.Phase
				if p.Path != "" {
					s.Path = p.Path
				}
				if p.Total > 0 {
					s.Total = p.Total
				}
				if p.Index > 0 {
					s.Index = p.Index
				}
				if p.TotalBytes > 0 {
					s.TotalBytes = p.TotalBytes
				}
				if p.Bytes > 0 {
					s.Bytes = p.Bytes
				}
			})
		},
	}

	hooks := csy_remote_sync_util.RealtimeHooks{
		OnPass: func(res csy_remote_sync_util.Result) {
			now := time.Now().Format("15:04:05")
			updateSync(func(s *syncStatus) {
				s.Passes++
				s.LastPass = now
				s.Uploaded += len(res.Uploaded)
				s.Downloaded += len(res.Downloaded)
				s.Skipped += res.Skipped
				s.Bytes += res.Bytes
				s.Phase = "waiting"
				s.Path = ""
				s.Index = 0
				s.Total = 0
				s.TotalBytes = 0
				s.Failed = ""
				s.Files = appendSyncedFiles(s.Files, res.Uploaded, res.Downloaded)
			})
			if len(res.Uploaded)+len(res.Downloaded) > 0 {
				logSync("这一轮：上传 %d，下载 %d，跳过 %d",
					len(res.Uploaded), len(res.Downloaded), res.Skipped)
			}
			if res.Transport != "" {
				changed := false
				updateSync(func(s *syncStatus) {
					if s.Transport != res.Transport {
						s.Transport = res.Transport
						changed = true
					}
				})
				if changed {
					logSync("传输方式：%s", transportLabel(res.Transport))
				}
			}
		},
		OnError: func(err error) {
			updateSync(func(s *syncStatus) { s.Failed = err.Error() })
			logSync("出错（会自动重试）：%v", err)
		},
		OnEvent: func(phase, message string) {
			switch phase {
			case "connect":
				if req.Direction == "pull" {
					logSync("已连上远端，开始按间隔检查远端改动")
				} else {
					logSync("已连上远端，开始盯着本地改动")
				}
			case "retry":
				if message != "" {
					logSync("%s", message)
				}
			}
		},
	}

	err := csy_remote_sync_util.Realtime(host.config(), opt,
		csy_remote_sync_util.RealtimeOptions{Poll: time.Duration(poll) * time.Second, Direction: req.Direction}, hooks)

	finished := time.Now().Format("2006-01-02 15:04:05")
	updateSync(func(s *syncStatus) {
		s.Running = false
		s.FinishedAt = finished
		s.Phase = "stopped"
		s.Path = ""
		if err != nil {
			s.State = "error"
			s.Failed = err.Error()
		} else {
			s.State = "stopped"
		}
	})
	if err != nil {
		logSync("实时同步结束：%v", err)
	} else {
		logSync("实时同步已停止")
	}
	if req.Name != "" {
		s := syncSnapshot()
		recordJobResult(req.Name, s.State, s.Failed)
	}
}

// watchPollSec 实时同步的远端轮询间隔（秒），默认 10 秒。
func watchPollSec(req syncRequest) int {
	if req.PollSec < 2 {
		return 10
	}
	return req.PollSec
}

// appendSyncedFiles 把这一轮的改动追加到「动过的文件」里，最多留最近 100 条。
func appendSyncedFiles(files, uploaded, downloaded []string) []string {
	for _, name := range uploaded {
		files = append(files, "上传 "+name)
	}
	for _, name := range downloaded {
		files = append(files, "拉取 "+name)
	}
	if len(files) > 100 {
		files = files[len(files)-100:]
	}
	return files
}

func stopSyncRun() syncStatus {
	syncJob.Lock()
	if syncJob.status.Running && syncJob.stop != nil {
		if !syncJob.stopping {
			syncJob.stopping = true
			close(syncJob.stop)
		}
	}
	syncJob.Unlock()
	if syncJob.stopping {
		logSync("收到取消请求，正在停…")
	}
	return syncSnapshot()
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	value := float64(n)
	for _, u := range units {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, u)
		}
	}
	return fmt.Sprintf("%.1f PB", value)
}

// mountSyncAPI 注册远程同步的接口（挂在 {prefix}/api/sync 下）。
func mountSyncAPI(g *gin.RouterGroup) {
	syncApi := g.Group("/sync")

	syncApi.GET("/hosts", define_api.WrapHandler(func(c *define_api.BasicContext) {
		list := publicSyncHosts()
		c.SendJsonOk(gin.H{"list": list, "count": len(list)})
	}))

	syncApi.POST("/hosts/save", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req SyncHost
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		req.Host = strings.TrimSpace(req.Host)
		req.User = strings.TrimSpace(req.User)
		req.PrivateKey = strings.TrimSpace(req.PrivateKey)
		req.KnownHosts = strings.TrimSpace(req.KnownHosts)
		req.Remark = strings.TrimSpace(req.Remark)
		if req.Name == "" {
			c.SendJsonErr("名称必填（页面按名称选主机）")
			return
		}
		if req.Host == "" {
			c.SendJsonErr("远端地址必填")
			return
		}
		if req.Port < 0 || req.Port > 65535 {
			c.SendJsonErr("端口不合法")
			return
		}
		if req.Port == 0 {
			req.Port = 22
		}
		if req.User == "" {
			req.User = "root"
		}
		list := loadSyncHosts()
		replaced := false
		for i := range list {
			if list[i].Name != req.Name {
				continue
			}
			// 页面不改密码 / 口令时留空：沿用原来的
			if req.Password == "" {
				req.Password = list[i].Password
			}
			if req.Passphrase == "" {
				req.Passphrase = list[i].Passphrase
			}
			list[i] = req
			replaced = true
			break
		}
		if !replaced {
			list = append(list, req)
		}
		if err := saveSyncHosts(list); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"saved": true, "hosts": publicSyncHosts()})
	}))

	syncApi.POST("/hosts/delete", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Name string `json:"name"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		list := loadSyncHosts()
		out := list[:0]
		for _, h := range list {
			if h.Name != req.Name {
				out = append(out, h)
			}
		}
		if err := saveSyncHosts(out); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"deleted": true, "hosts": publicSyncHosts()})
	}))

	syncApi.POST("/probe", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Host string `json:"host"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		host, ok := findSyncHost(req.Host)
		if !ok {
			c.SendJsonErr("没有找到名为 " + req.Host + " 的远端主机")
			return
		}
		c.SendJsonOk(csy_remote_sync_util.Probe(host.config()))
	}))

	syncApi.POST("/jobs/save", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var job SyncJob
		if err := c.ShouldBindJSON(&job); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		job.Name = strings.TrimSpace(job.Name)
		job.Host = strings.TrimSpace(job.Host)
		job.LocalDir = strings.TrimSpace(job.LocalDir)
		job.RemoteDir = strings.TrimSpace(job.RemoteDir)
		job.Direction = strings.ToLower(strings.TrimSpace(job.Direction))
		job.Mode = strings.ToLower(strings.TrimSpace(job.Mode))
		job.Direction, job.Mode = normalizeSyncDirectionMode(job.Direction, job.Mode)
		if job.Name == "" {
			c.SendJsonErr("任务名必填（一条任务一个名字，可存多条）")
			return
		}
		if job.Host == "" {
			c.SendJsonErr("先选一台远端主机")
			return
		}
		if _, ok := findSyncHost(job.Host); !ok {
			c.SendJsonErr("没有找到名为 " + job.Host + " 的远端主机")
			return
		}
		if job.LocalDir == "" {
			c.SendJsonErr("本地目录必填")
			return
		}
		if job.RemoteDir == "" {
			c.SendJsonErr("远端目录必填")
			return
		}
		if job.Direction != "push" && job.Direction != "pull" && job.Direction != "both" {
			c.SendJsonErr("方向只能是 push、pull 或 both")
			return
		}
		if job.Mode != "once" && job.Mode != "realtime" {
			c.SendJsonErr("同步方式只能是一次（once）或实时（realtime）")
			return
		}
		if job.Concurrency <= 0 {
			job.Concurrency = 4
		}
		if job.Mode == "realtime" {
			job.DryRun = false
			if job.PollSec < 2 {
				job.PollSec = 10
			}
		}
		old, _ := findSyncJob(job.Name)
		job.LastRunAt = old.LastRunAt
		job.LastState = old.LastState
		job.LastError = old.LastError
		if err := upsertSyncJob(job); err != nil {
			c.SendJsonErr(err)
			return
		}
		list := loadSyncJobs()
		c.SendJsonOk(gin.H{"saved": true, "list": list, "count": len(list)})
	}))

	syncApi.POST("/jobs/delete", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Name string `json:"name"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		list := loadSyncJobs()
		out := list[:0]
		for _, j := range list {
			if j.Name != req.Name {
				out = append(out, j)
			}
		}
		if err := saveSyncJobs(out); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"deleted": true, "list": out, "count": len(out)})
	}))

	syncApi.GET("/jobs", define_api.WrapHandler(func(c *define_api.BasicContext) {
		list := loadSyncJobs()
		c.SendJsonOk(gin.H{"list": list, "count": len(list)})
	}))

	syncApi.POST("/run", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req syncRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		status, err := startSyncRun(req)
		if err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(status)
	}))

	syncApi.GET("/status", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(syncSnapshot())
	}))

	syncApi.POST("/stop", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(stopSyncRun())
	}))
}
