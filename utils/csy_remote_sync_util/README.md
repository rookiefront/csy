# utils\csy_remote_sync_util锛坧ackage csy_remote_sync_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_remote_sync_util"`

## API 涓€瑙?
```
package csy_remote_sync_util // import "github.com/front-ck996/csy/utils/csy_remote_sync_util"

Package csy_remote_sync_util 用 SSH / SFTP 把目录同步到远端机器（或从远端拉回）， rsync 式增量：只传大小 /
修改时间变了的文件；先写 .part 再改名，传一半断掉不会留坏文件。

最小用法：

    cfg := csy_remote_sync_util.Config{Host: "192.168.188.225", User: "root", Password: "xxx"}
    res, err := csy_remote_sync_util.Sync(cfg, csy_remote_sync_util.Options{
        LocalDir:  `D:\build\app`,
        RemoteDir: "/root/app",
        Ignore:    []string{"*.log", "tmp/**"},
        Delete:    true, // 远端多出来的文件也删掉（默认关）
    })
    fmt.Println(res.Uploaded, res.Skipped, res.Bytes, res.Elapsed)

连接信息建议放 YAML 里由 LoadConfig 读（host / port / user / password 或 privateKey），
不要写死在代码里。

注意：
  - 软链接不跟（避免跟着同步把远端目录搞乱）；
  - 优先走 sshd 的 sftp 子系统；子系统没开会自动直接 exec sftp-server； 连 sftp-server 都没有时退回「SSH
    命令直连」（cat / mv / rm）， 所以不需要改远端配置也能同步（和 Xftp 自动用 SCP 一个道理）；
  - 目标是 Windows 时 rename 不能覆盖，所以上传会先删目标文件再改名；
  - Delete 会删掉目标端多出来的文件，开之前先用 DryRun 看一眼要动哪些。

const TransportSFTP = "sftp" ...
var ErrCanceled = errors.New("同步已取消")
func Dial(cfg Config) (*ssh.Client, *sftp.Client, error)
func Realtime(cfg Config, opt Options, rt RealtimeOptions, hooks RealtimeHooks) error
func DialFS(cfg Config) (*ssh.Client, remoteFS, string, error)
type Config struct{ ... }
    func FindConfig(list []Config, name string) (Config, error)
    func LoadConfig(path string) ([]Config, error)
type Options struct{ ... }
type ProbeResult struct{ ... }
    func Probe(cfg Config) ProbeResult
type Progress struct{ ... }
type RealtimeHooks struct{ ... }
type RealtimeOptions struct{ ... }
type Result struct{ ... }
    func Pull(cfg Config, opt Options) (Result, error)
    func Sync(cfg Config, opt Options) (Result, error)
    func SyncBoth(cfg Config, opt Options) (Result, error)
```
