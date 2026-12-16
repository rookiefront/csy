// Package csy_remote_sync_util 用 SSH / SFTP 把目录同步到远端机器（或从远端拉回），
// rsync 式增量：只传大小 / 修改时间变了的文件；先写 .part 再改名，传一半断掉不会留坏文件。
//
// 最小用法：
//
//	cfg := csy_remote_sync_util.Config{Host: "192.168.188.225", User: "root", Password: "xxx"}
//	res, err := csy_remote_sync_util.Sync(cfg, csy_remote_sync_util.Options{
//	    LocalDir:  `D:\build\app`,
//	    RemoteDir: "/root/app",
//	    Ignore:    []string{"*.log", "tmp/**"},
//	    Delete:    true, // 远端多出来的文件也删掉（默认关）
//	})
//	fmt.Println(res.Uploaded, res.Skipped, res.Bytes, res.Elapsed)
//
// 连接信息建议放 YAML 里由 LoadConfig 读（host / port / user / password 或 privateKey），
// 不要写死在代码里。
//
// 注意：
//   - 软链接不跟（避免跟着同步把远端目录搞乱）；
//   - 远端要开 sftp 子系统（Linux 一般自带，Windows 装 OpenSSH Server 也自带）；
//   - 目标是 Windows 时 rename 不能覆盖，所以上传会先删目标文件再改名；
//   - Delete 会删掉目标端多出来的文件，开之前先用 DryRun 看一眼要动哪些。
package csy_remote_sync_util

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"gopkg.in/yaml.v3"
)

// Config 一台远端机器的连接配置（密码 / 私钥二选一，私钥优先）。
type Config struct {
	Name       string `yaml:"name" json:"name"`             // 配置文件里给这台机器起的名字
	Host       string `yaml:"host" json:"host"`             // 例如 192.168.188.225
	Port       int    `yaml:"port" json:"port"`             // 留空 = 22
	User       string `yaml:"user" json:"user"`             // 留空 = root
	Password   string `yaml:"password" json:"password"`     // 密码登录
	PrivateKey string `yaml:"privateKey" json:"privateKey"` // 私钥文件路径
	Passphrase string `yaml:"passphrase" json:"passphrase"` // 私钥口令（有加密才填）
	KnownHosts string `yaml:"knownHosts" json:"knownHosts"` // 服务器公钥文件（known_hosts 行的公钥部分，ssh-rsa AAAA...）；留空 = 不校验主机指纹
	TimeoutSec int    `yaml:"timeoutSec" json:"timeoutSec"` // 连接超时（秒），留空 = 15
}

// LoadConfig 从 YAML 读远端配置，支持三种写法：
//
//	单个对象：host: 1.2.3.4 / user: root
//	对象数组：- name: a / ...  - name: b / ...
//	带包裹：hosts: [ {...}, {...} ]
func LoadConfig(path string) ([]Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读同步配置失败：%w", err)
	}
	list := make([]Config, 0, 4)
	var single Config
	if err := yaml.Unmarshal(data, &single); err == nil && single.Host != "" {
		return append(list, single), nil
	}
	if err := yaml.Unmarshal(data, &list); err == nil && len(list) > 0 {
		return list, nil
	}
	var wrapper struct {
		Hosts []Config `yaml:"hosts"`
	}
	if err := yaml.Unmarshal(data, &wrapper); err != nil {
		return nil, fmt.Errorf("同步配置格式不对：%w", err)
	}
	if len(wrapper.Hosts) == 0 {
		return nil, fmt.Errorf("同步配置里没有 host：%s", path)
	}
	return wrapper.Hosts, nil
}

// FindConfig 按名字找一台；名字为空时取第一台。
func FindConfig(list []Config, name string) (Config, error) {
	if len(list) == 0 {
		return Config{}, fmt.Errorf("没有可用的远端配置")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return list[0], nil
	}
	for _, cfg := range list {
		if cfg.Name == name {
			return cfg, nil
		}
	}
	return Config{}, fmt.Errorf("没有找到名为 %s 的远端配置", name)
}

// sftpFixHint 打开 SFTP 失败时给的操作提示。
const sftpFixHint = "在远端确认 sshd 开了 sftp 子系统：/etc/ssh/sshd_config 里要有 " +
	"`Subsystem sftp internal-sftp`（或指向 /usr/lib/openssh/sftp-server），改完重启 sshd；" +
	"没装的话 Debian/Ubuntu 装 openssh-sftp-server、Alpine 装 openssh-sftp-server、" +
	"Windows 装 OpenSSH Server 并启动 sshd 服务"

// Dial 连远端，返回 SSH 和 SFTP 客户端（调用方负责 Close）。
//
// 优先走 sshd 的 sftp 子系统；子系统没配好但机器上装了 sftp-server 时，
// 会自动退回「直接 exec sftp-server」的方式（很多服务器就是这条没配）。
func Dial(cfg Config) (*ssh.Client, *sftp.Client, error) {
	client, err := dialSSH(cfg)
	if err != nil {
		return nil, nil, err
	}
	sftpClient, sftpErr := sftp.NewClient(client)
	if sftpErr == nil {
		return client, sftpClient, nil
	}
	if fallback, fbErr := openSFTPViaExec(client); fbErr == nil {
		return client, fallback, nil
	}
	_ = client.Close()
	return nil, nil, fmt.Errorf("打开 SFTP 失败（远端要开 sftp 子系统）：%w（%s）", sftpErr, sftpFixHint)
}

// dialSSH 只建 SSH 连接。
func dialSSH(cfg Config) (*ssh.Client, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return nil, fmt.Errorf("远端 host 必填")
	}
	port := cfg.Port
	if port <= 0 {
		port = 22
	}
	user := strings.TrimSpace(cfg.User)
	if user == "" {
		user = "root"
	}
	retry := 15
	if cfg.TimeoutSec > 0 {
		retry = cfg.TimeoutSec
	}
	timeout := time.Duration(retry) * time.Second

	auth, err := authMethods(cfg)
	if err != nil {
		return nil, err
	}
	clientConfig := &ssh.ClientConfig{
		User: user,
		Auth: auth,
		// 默认不校验主机指纹（个人内网工具）；要严格校验就配 knownHosts
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         timeout,
	}
	if path := strings.TrimSpace(cfg.KnownHosts); path != "" {
		callback, err := fixedHostKeyCallback(path)
		if err != nil {
			return nil, err
		}
		clientConfig.HostKeyCallback = callback
	}

	address := net.JoinHostPort(host, strconv.Itoa(port))
	client, err := ssh.Dial("tcp", address, clientConfig)
	if err != nil {
		return nil, fmt.Errorf("SSH 连接 %s 失败：%w", address, err)
	}
	return client, nil
}

// sftpServerPaths 子系统不可用时按顺序试着直接启动这些 sftp-server。
var sftpServerPaths = []string{
	"sftp-server", // PATH 里有就直接用
	"/usr/lib/openssh/sftp-server",
	"/usr/libexec/openssh/sftp-server",
	"/usr/libexec/sftp-server",
	"/usr/lib/sftp-server",
	"/usr/local/libexec/sftp-server",
	"/opt/homebrew/opt/openssh/libexec/sftp-server",
	`C:\Windows\System32\OpenSSH\sftp-server.exe`,
}

// openSFTPViaExec 不走 subsystem，直接 exec sftp-server，再用管道接成 SFTP 客户端。
func openSFTPViaExec(client *ssh.Client) (*sftp.Client, error) {
	var lastErr error
	for _, path := range sftpServerPaths {
		session, err := client.NewSession()
		if err != nil {
			return nil, err
		}
		session.Stderr = io.Discard
		stdin, err := session.StdinPipe()
		if err != nil {
			_ = session.Close()
			lastErr = err
			continue
		}
		stdout, err := session.StdoutPipe()
		if err != nil {
			_ = session.Close()
			lastErr = err
			continue
		}
		if err := session.Start(path); err != nil {
			_ = session.Close()
			lastErr = err
			continue
		}
		type opened struct {
			client *sftp.Client
			err    error
		}
		done := make(chan opened, 1)
		go func() {
			c, err := sftp.NewClientPipe(stdout, stdin)
			done <- opened{client: c, err: err}
		}()
		select {
		case got := <-done:
			if got.err != nil {
				_ = session.Close()
				lastErr = got.err
				continue
			}
			// 远端 sftp-server 退出后把 session 收掉
			go func() {
				_ = session.Wait()
				_ = session.Close()
			}()
			return got.client, nil
		case <-time.After(5 * time.Second):
			_ = session.Close()
			lastErr = fmt.Errorf("%s 启动后没有响应（超时）", path)
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("没找到可用的 sftp-server")
	}
	return nil, lastErr
}

// ProbeResult 远端体检结果（页面上的「检测」按钮用）。
type ProbeResult struct {
	SSH        bool     `json:"ssh"`
	SFTP       bool     `json:"sftp"`
	Fallback   bool     `json:"fallback"` // 子系统不可用，但直接 exec sftp-server 能用
	System     string   `json:"system"`
	Servers    []string `json:"servers"`       // 远端找到的 sftp-server
	SSHDSubsys string   `json:"sshdSubsystem"` // sshd_config 里的 Subsystem 行
	Error      string   `json:"error"`         // 原始错误（SFTP 打不开时）
	Hint       string   `json:"hint"`          // 给人看的修法
}

// Probe 连远端做一次体检：SSH / SFTP 能不能用、远端系统、有没有 sftp-server、
// sshd 里的 Subsystem 配置。SFTP 打不开时把原因和修法一起返回。
func Probe(cfg Config) ProbeResult {
	res := ProbeResult{}
	client, err := dialSSH(cfg)
	if err != nil {
		res.Error = err.Error()
		res.Hint = "SSH 都连不上：先确认地址 / 端口 / 账号密码或私钥，以及远端 sshd 在跑"
		return res
	}
	defer client.Close()
	res.SSH = true

	if c, err := sftp.NewClient(client); err == nil {
		res.SFTP = true
		_ = c.Close()
	} else {
		res.Error = err.Error()
		if fb, fbErr := openSFTPViaExec(client); fbErr == nil {
			res.SFTP = true
			res.Fallback = true
			_ = fb.Close()
		} else {
			res.Hint = sftpFixHint
		}
	}

	res.System = strings.TrimSpace(runRemote(client, "uname -a 2>/dev/null || ver 2>/dev/null"))
	servers := strings.TrimSpace(runRemote(client,
		`sh -c 'for p in /usr/lib/openssh/sftp-server /usr/libexec/openssh/sftp-server /usr/libexec/sftp-server /usr/lib/sftp-server /usr/local/libexec/sftp-server; do [ -x "$p" ] && echo "$p"; done; command -v sftp-server 2>/dev/null' 2>/dev/null`))
	if servers != "" {
		res.Servers = strings.Split(servers, "\n")
	}
	res.SSHDSubsys = strings.TrimSpace(runRemote(client,
		`grep -i '^[[:space:]]*Subsystem' /etc/ssh/sshd_config /usr/local/etc/ssh/sshd_config 2>/dev/null`))
	return res
}

// runRemote 在远端跑一条命令，最多等 6 秒（体检不能卡住页面）。
func runRemote(client *ssh.Client, cmd string) string {
	session, err := client.NewSession()
	if err != nil {
		return ""
	}
	defer session.Close()
	done := make(chan string, 1)
	go func() {
		out, _ := session.CombinedOutput(cmd)
		done <- string(out)
	}()
	select {
	case out := <-done:
		return out
	case <-time.After(6 * time.Second):
		_ = session.Close()
		return ""
	}
}

// authMethods 私钥优先，其次密码（再补一个 keyboard-interactive，兼容要 PAM 的机器）。
func authMethods(cfg Config) ([]ssh.AuthMethod, error) {
	methods := make([]ssh.AuthMethod, 0, 3)
	if path := strings.TrimSpace(cfg.PrivateKey); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读私钥失败：%w", err)
		}
		var signer ssh.Signer
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(raw, []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(raw)
		}
		if err != nil {
			return nil, fmt.Errorf("解析私钥失败：%w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if cfg.Password != "" {
		password := cfg.Password
		methods = append(methods,
			ssh.Password(password),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = password
				}
				return answers, nil
			}),
		)
	}
	if len(methods) == 0 {
		return nil, fmt.Errorf("请至少配置 password 或 privateKey")
	}
	return methods, nil
}

func fixedHostKeyCallback(path string) (ssh.HostKeyCallback, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读主机公钥失败：%w", err)
	}
	// 文件里可以是 `ssh-rsa AAAA...` 这种公钥，也可以是 known_hosts 里「主机 公钥」的一行
	if _, _, pubKey, _, _, parseErr := ssh.ParseKnownHosts(data); parseErr == nil && pubKey != nil {
		return ssh.FixedHostKey(pubKey), nil
	}
	pubKey, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return nil, fmt.Errorf("解析主机公钥失败：%w", err)
	}
	return ssh.FixedHostKey(pubKey), nil
}
