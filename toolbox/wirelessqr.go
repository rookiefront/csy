package toolbox

import (
	"errors"
	"sync"
	"time"

	"github.com/front-ck996/csy/utils/csy_android_util"
	"github.com/front-ck996/csy/utils/csy_qrcode_util"
)

// 无线调试「二维码配对」的流程：
//
//	面板出码 → 设备扫码 → 设备广播 _adb-tls-pairing._tcp → 这里认领并 adb pair
//	→ 设备再广播 _adb-tls-connect._tcp（实例名是配对返回的 guid）→ adb connect
//
// 全程后台跑，页面轮询 /android/wireless/qr/status 看进度。

const (
	qrStateIdle      = "idle"      // 没开始 / 已结束
	qrStateWaiting   = "waiting"   // 出码了，等设备扫
	qrStatePairing   = "pairing"   // 认领到设备，正在 adb pair
	qrStatePaired    = "paired"    // 配对成功，但没自动连上
	qrStateConnected = "connected" // 配对 + 连接都好了
	qrStateError     = "error"     // 超时 / 取消 / 失败

	qrPairWaitTimeout = 3 * time.Minute  // 等扫码的上限
	qrConnectTimeout  = 30 * time.Second // 配对后等连接服务出现的上限
	qrBrowseWait      = 2 * time.Second  // 每轮 mDNS 查询收集多久
)

var errQRBusy = errors.New("已经有一个二维码在等扫码，先取消或等它超时")

// qrPairStatus 二维码配对任务的状态（整包返回给页面）
type qrPairStatus struct {
	Running     bool   `json:"running"`
	State       string `json:"state"`
	ServiceName string `json:"serviceName"`
	Password    string `json:"password"`
	Payload     string `json:"payload"`
	QRCode      string `json:"dataUri"`
	Addr        string `json:"addr"`
	Guid        string `json:"guid"`
	Output      string `json:"output"`
	Error       string `json:"error"`
	StartedAt   string `json:"startedAt"`
	FinishedAt  string `json:"finishedAt"`
}

var (
	qrPairMu   sync.Mutex
	qrPair     = qrPairStatus{State: qrStateIdle}
	qrPairStop chan struct{}
)

func qrPairSnapshot() qrPairStatus {
	qrPairMu.Lock()
	defer qrPairMu.Unlock()
	return qrPair
}

// startQRPair 生成二维码并在后台等设备扫码。
func startQRPair() (qrPairStatus, error) {
	pairing := csy_android_util.NewQRPairing()
	dataURI, err := csy_qrcode_util.DataURI(pairing.Payload, 320)
	if err != nil {
		return qrPairStatus{}, err
	}

	qrPairMu.Lock()
	defer qrPairMu.Unlock()
	if qrPair.Running {
		return qrPair, errQRBusy
	}
	stop := make(chan struct{})
	qrPairStop = stop
	qrPair = qrPairStatus{
		Running:     true,
		State:       qrStateWaiting,
		ServiceName: pairing.ServiceName,
		Password:    pairing.Password,
		Payload:     pairing.Payload,
		QRCode:      dataURI,
		StartedAt:   time.Now().Format("2006-01-02 15:04:05"),
	}
	snapshot := qrPair
	go runQRPair(pairing, stop)
	return snapshot, nil
}

// stopQRPair 取消等待。只关掉停止信号，任务状态由后台协程自己收尾
// （下一轮轮询就会结束），这样已经配对成功的结果不会被「已取消」盖掉。
func stopQRPair() qrPairStatus {
	qrPairMu.Lock()
	if qrPair.Running && qrPairStop != nil {
		close(qrPairStop)
		qrPairStop = nil
	}
	snapshot := qrPair
	qrPairMu.Unlock()
	return snapshot
}

// runQRPair 后台等设备扫码 → 配对 → 连接，状态随时可以被页面读走。
func runQRPair(pairing csy_android_util.QRPairing, stop chan struct{}) {
	resolver := androidResolver()

	// 1. 等设备扫码后广播的配对服务（名字就是二维码里的服务名）
	svc, canceled := waitQRService(resolver, pairing.ServiceName, csy_android_util.ServicePairing, qrPairWaitTimeout, stop)
	if canceled {
		finishQRPair(qrStateError, "", "", "已取消二维码配对")
		return
	}
	if svc.Address == "" {
		finishQRPair(qrStateError, "", "", "等扫码超时（"+qrPairWaitTimeout.String()+"）：设备没出现，确认手机和电脑在同一个局域网、无线调试已打开后重试")
		return
	}

	// 2. 配对
	updateQRPair(func(s *qrPairStatus) {
		s.State = qrStatePairing
		s.Addr = svc.Address
	})
	out, err := resolver.PairWireless(svc.Address, pairing.Password)
	if err != nil {
		finishQRPair(qrStateError, svc.Address, out, err.Error())
		return
	}
	guid := csy_android_util.PairGUID(out)
	updateQRPair(func(s *qrPairStatus) {
		s.Guid = guid
		s.Output = out
	})

	// 3. 配对成功后设备会广播 _adb-tls-connect._tcp（实例名 = guid），连上它
	if guid != "" {
		if connectSvc, ok := waitQRService(resolver, guid, csy_android_util.ServiceConnect, qrConnectTimeout, stop); ok && connectSvc.Address != "" {
			connectOut, coutErr := resolver.ConnectWireless(connectSvc.Address)
			if coutErr == nil {
				finishQRPair(qrStateConnected, connectSvc.Address, out+"\n"+connectOut, "")
				return
			}
			finishQRPair(qrStatePaired, svc.Address, out+"\n连接失败："+coutErr.Error()+"\n"+connectOut, "")
			return
		}
	}
	// 没认领到连接服务（或没 guid）：配对是成功的，让页面提示手动「连接」
	finishQRPair(qrStatePaired, svc.Address, out, "")
}

// waitQRService 一轮一轮找可以无线调试的服务（每轮自己发 mDNS 查询，本身就是等待）；
// ok=false 表示没等到（超时或取消）。
func waitQRService(resolver csy_android_util.Resolver, name, kind string, timeout time.Duration, stop <-chan struct{}) (csy_android_util.WirelessService, bool) {
	deadline := time.Now().Add(timeout)
	for {
		svc, ok, err := resolver.FindWirelessService(name, kind, qrBrowseWait)
		if err == nil && ok {
			return svc, false
		}
		if time.Now().After(deadline) {
			return csy_android_util.WirelessService{}, false
		}
		select {
		case <-stop:
			return csy_android_util.WirelessService{}, true
		default:
		}
	}
}

func updateQRPair(apply func(*qrPairStatus)) {
	qrPairMu.Lock()
	defer qrPairMu.Unlock()
	apply(&qrPair)
}

// finishQRPair 收尾：Mark 任务结束；error 为空表示成功。
func finishQRPair(state, addr, output, failure string) {
	qrPairMu.Lock()
	defer qrPairMu.Unlock()
	qrPair.Running = false
	qrPair.State = state
	if addr != "" {
		qrPair.Addr = addr
	}
	if output != "" {
		qrPair.Output = output
	}
	qrPair.Error = failure
	qrPair.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
	qrPairStop = nil
}
