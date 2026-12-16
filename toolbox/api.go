package toolbox

import (
	"runtime"
	"strings"
	"time"

	"github.com/front-ck996/csy/define_api"
	"github.com/front-ck996/csy/utils/csy_android_util"
	"github.com/front-ck996/csy/utils/csy_env_util"
	"github.com/front-ck996/csy/utils/csy_flutter_util"
	"github.com/front-ck996/csy/utils/csy_jdk_util"
	"github.com/front-ck996/csy/utils/csy_proxy_util"
	"github.com/front-ck996/csy/utils/csy_sysproxy_util"
	"github.com/gin-gonic/gin"
)

func androidResolver() csy_android_util.Resolver {
	return csy_android_util.Resolver{Runner: runner{module: "android"}, Env: envValue}
}

// mountAPI 注册工具箱的全部接口，路径在传入 group 的 {prefix}/api 下
// （页面由 RegisterGroup 一起挂，前端用相对地址 api/xxx 调用，挂到哪个前缀都能用）。
func mountAPI(group *gin.RouterGroup) {
	g := group.Group("/api")

	// 每个开发环境的「目录设置」：value 是项目变量里存的值（空=用默认），
	// effective 是当前实际生效的路径（含默认 / PATH 推断），default 是默认值。
	g.GET("/dirs", define_api.WrapHandler(func(c *define_api.BasicContext) {
		android := androidResolver()
		item := func(key, fallback string) gin.H {
			return gin.H{
				"key":       key,
				"value":     strings.TrimSpace(envValue(key, "")),
				"effective": envValue(key, fallback),
				"default":   fallback,
			}
		}
		c.SendJsonOk(gin.H{
			"java": gin.H{"root": item("JAVA_INSTALL_ROOT", jdkRoot())},
			"flutter": gin.H{"bin": gin.H{
				"key":       "FLUTTER_PATH",
				"value":     strings.TrimSpace(envValue("FLUTTER_PATH", "")),
				"effective": csy_flutter_util.BinPath(envValue),
				"default":   "flutter",
			}},
			"android": gin.H{
				"sdkRoot":    item("ANDROID_SDK_ROOT", android.SDKRoot()),
				"emulator":   item("EMULATOR_PATH", android.EmulatorPath()),
				"avdmanager": item("AVDMANAGER_PATH", android.AvdmanagerPath()),
				"avdHome":    item("ANDROID_AVD_HOME", ""),
			},
		})
	}))

	// ---------------- 环境变量 ----------------
	g.GET("/env/list", define_api.WrapHandler(func(c *define_api.BasicContext) {
		list, err := loadEnvVars()
		if err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"list": list, "count": len(list)})
	}))

	g.GET("/env/windows", define_api.WrapHandler(func(c *define_api.BasicContext) {
		system, user, err := csy_env_util.ReadWindowsEnvVars()
		systemPath, systemRest := csy_env_util.SplitPathVars(system, ";")
		userPath, userRest := csy_env_util.SplitPathVars(user, ";")
		sep := ":"
		if runtime.GOOS == "windows" {
			sep = ";"
		}
		data := gin.H{
			"platform":      runtime.GOOS,
			"pathSeparator": sep,
			"system":        systemRest,
			"user":          userRest,
			"systemPath":    systemPath,
			"userPath":      userPath,
		}
		if err != nil {
			data["error"] = err.Error()
		}
		c.SendJsonOk(data)
	}))

	g.POST("/env/save", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Name        string `json:"name"`
			Value       string `json:"value"`
			Description string `json:"description"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		req.Value = strings.TrimSpace(req.Value)
		req.Description = strings.TrimSpace(req.Description)
		if !csy_env_util.ValidName(req.Name) {
			c.SendJsonErr("变量名只能使用字母、数字、下划线，且不能以数字开头")
			return
		}
		if err := saveEnvVar(req.Name, req.Value, req.Description); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"name": req.Name, "value": req.Value, "description": req.Description})
	}))

	g.POST("/env/delete", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Name string `json:"name"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		if err := deleteEnvVar(strings.TrimSpace(req.Name)); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"deleted": true, "name": req.Name})
	}))

	// ---------------- 代理管理（可多条，每个模块自选） ----------------
	g.GET("/proxy/list", define_api.WrapHandler(func(c *define_api.BasicContext) {
		modules := loadProxyModules()
		list := make([]gin.H, 0, len(ProxyModules))
		for _, m := range ProxyModules {
			list = append(list, gin.H{"key": m.Key, "label": m.Label, "proxyId": modules[m.Key]})
		}
		proxies := loadProxies()
		c.SendJsonOk(gin.H{"proxies": proxies, "modules": list, "count": len(proxies)})
	}))

	g.POST("/proxy/save", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req ProxyProfile
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			c.SendJsonErr("代理名称必填")
			return
		}
		cfg := csy_proxy_util.Config{HTTPProxy: req.HTTPProxy, HTTPSProxy: req.HTTPSProxy, NoProxy: req.NoProxy}
		if err := cfg.Normalize(); err != nil {
			c.SendJsonErr(err)
			return
		}
		req.HTTPProxy, req.HTTPSProxy, req.NoProxy = cfg.HTTPProxy, cfg.HTTPSProxy, cfg.NoProxy

		list := loadProxies()
		if strings.TrimSpace(req.ID) == "" {
			req.ID = newProxyID()
			list = append(list, req)
		} else {
			found := false
			for i := range list {
				if list[i].ID == req.ID {
					list[i] = req
					found = true
					break
				}
			}
			if !found {
				list = append(list, req)
			}
		}
		if err := saveProxies(list); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"proxy": req, "proxies": list})
	}))

	g.POST("/proxy/delete", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			ID string `json:"id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		list := loadProxies()
		out := list[:0]
		for _, p := range list {
			if p.ID != req.ID {
				out = append(out, p)
			}
		}
		if err := saveProxies(out); err != nil {
			c.SendJsonErr(err)
			return
		}
		// 删掉代理后，把指向它的模块选择清掉
		modules := loadProxyModules()
		for key, id := range modules {
			if id == req.ID {
				modules[key] = ""
			}
		}
		_ = saveProxyModules(modules)
		c.SendJsonOk(gin.H{"deleted": true, "proxies": out})
	}))

	// 模块选代理：proxyId 为空 = 这个模块不用代理
	g.POST("/proxy/module", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Module  string `json:"module"`
			ProxyID string `json:"proxyId"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.Module = strings.TrimSpace(req.Module)
		if !validProxyModule(req.Module) {
			c.SendJsonErr("不认识的模块: " + req.Module)
			return
		}
		req.ProxyID = strings.TrimSpace(req.ProxyID)
		if req.ProxyID != "" {
			if _, ok := findProxy(req.ProxyID); !ok {
				c.SendJsonErr("代理不存在: " + req.ProxyID)
				return
			}
		}
		modules := loadProxyModules()
		modules[req.Module] = req.ProxyID
		if err := saveProxyModules(modules); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"module": req.Module, "proxyId": req.ProxyID})
	}))

	// ---------------- 全局代理（系统代理 + 系统环境变量） ----------------
	g.GET("/proxy/global", define_api.WrapHandler(func(c *define_api.BasicContext) {
		id := globalProxyID()
		status, err := csy_sysproxy_util.Current()
		data := gin.H{"proxyId": id, "status": status}
		if p, ok := findProxy(id); ok {
			data["proxy"] = p
		}
		if err != nil {
			data["error"] = err.Error()
		}
		c.SendJsonOk(data)
	}))

	g.POST("/proxy/global", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			ID string `json:"id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		profile, ok := findProxy(strings.TrimSpace(req.ID))
		if !ok {
			c.SendJsonErr("代理不存在，先保存一条代理")
			return
		}
		cfg := csy_sysproxy_util.Config{
			HTTPProxy:  profile.HTTPProxy,
			HTTPSProxy: profile.HTTPSProxy,
			NoProxy:    profile.NoProxy,
		}
		if err := csy_sysproxy_util.Apply(cfg); err != nil {
			c.SendJsonErr(err)
			return
		}
		if err := setGlobalProxyID(profile.ID); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"proxyId": profile.ID, "applied": true, "message": "已设为系统全局代理（重启浏览器/新开程序生效）"})
	}))

	g.POST("/proxy/global/disable", define_api.WrapHandler(func(c *define_api.BasicContext) {
		if err := csy_sysproxy_util.Clear(); err != nil {
			c.SendJsonErr(err)
			return
		}
		_ = setGlobalProxyID("")
		c.SendJsonOk(gin.H{"disabled": true, "message": "已关闭系统全局代理"})
	}))

	// ---------------- Java ----------------
	g.GET("/java/catalog", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(gin.H{
			"os":   runtime.GOOS,
			"arch": runtime.GOARCH,
			"list": csy_jdk_util.Catalog(runtime.GOOS, runtime.GOARCH),
		})
	}))

	g.GET("/java/list", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(gin.H{
			"root":    jdkRoot(),
			"current": envValue("JAVA_HOME", ""),
			"list":    jdkManager().List(),
			"install": javaSnapshot(),
		})
	}))

	g.POST("/java/install", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			URL string `json:"url"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.URL = strings.TrimSpace(req.URL)
		if !strings.HasPrefix(req.URL, "http://") && !strings.HasPrefix(req.URL, "https://") {
			c.SendJsonErr("下载地址必须是 http(s) 链接")
			return
		}
		if err := startJavaInstall(req.URL); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"started": true, "url": req.URL})
	}))

	g.GET("/java/install/status", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(javaSnapshot())
	}))

	g.POST("/java/use", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Home string `json:"home"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		env, warnings, err := useJDK(req.Home)
		if err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{
			"JAVA_HOME": env["JAVA_HOME"],
			"warnings":  warnings,
			"message":   "已切换，之后面板执行的命令都用这套 JDK",
		})
	}))

	// ---------------- Flutter ----------------
	g.GET("/flutter/status", define_api.WrapHandler(func(c *define_api.BasicContext) {
		bin := csy_flutter_util.BinPath(envValue)
		data := gin.H{"bin": bin}
		version, versionErr := csy_flutter_util.Version(flutterRunner{module: "flutter"}, bin)
		data["version"] = version
		if versionErr != nil {
			data["error"] = versionErr.Error()
		}
		if out, err := (runner{module: "flutter"}).Run("", bin, "emulators"); err != nil {
			data["raw"] = out
			if _, exists := data["error"]; !exists {
				data["error"] = "flutter emulators 执行失败: " + err.Error()
			}
		} else {
			list, perr := csy_flutter_util.ParseEmulators(out)
			data["emulators"] = list
			data["raw"] = out
			if perr != nil {
				data["error"] = perr.Error()
			}
		}
		c.SendJsonOk(data)
	}))

	// ---------------- Android 已连接设备 / 无线调试 ----------------
	// ---------------- Android 版本 / 系统镜像下载 ----------------
	g.GET("/android/versions", define_api.WrapHandler(func(c *define_api.BasicContext) {
		resolver := androidResolver()
		abi := csy_android_util.DefaultABI()
		list := make([]gin.H, 0, 16)
		for _, v := range csy_android_util.Versions() {
			list = append(list, gin.H{
				"api":       v.API,
				"name":      v.Name,
				"image":     csy_android_util.SystemImage(v.API, "google_apis", abi),
				"installed": resolver.HasSystemImage(v.API, "google_apis", abi),
			})
		}
		c.SendJsonOk(gin.H{"list": list, "abi": abi, "job": imageJobSnapshot()})
	}))

	g.POST("/android/install-image", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			API int    `json:"api"`
			Tag string `json:"tag"`
			ABI string `json:"abi"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		if req.API < 21 || req.API > 40 {
			c.SendJsonErr("Android 版本不合法")
			return
		}
		if err := startImageInstall(req.API, req.Tag, req.ABI); err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(gin.H{"started": true, "api": req.API})
	}))

	g.GET("/android/install-status", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(imageJobSnapshot())
	}))

	g.POST("/android/stop", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Serial string `json:"serial"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		out, err := androidResolver().StopEmulator(req.Serial)
		if err != nil {
			c.SendJsonErr(err.Error() + "\n" + out)
			return
		}
		c.SendJsonOk(gin.H{"stopped": true, "serial": req.Serial})
	}))

	g.GET("/android/devices", define_api.WrapHandler(func(c *define_api.BasicContext) {
		list, adb, err := androidResolver().ListADBDevices()
		if err != nil {
			c.SendJsonErr(err.Error())
			return
		}
		c.SendJsonOk(gin.H{"list": list, "adb": adb, "count": len(list)})
	}))

	g.GET("/android/wireless/services", define_api.WrapHandler(func(c *define_api.BasicContext) {
		resolver := androidResolver()
		// adb 那套在 Windows 上要 Bonjour，没装就自己发 mDNS 查询，见 DiscoverWireless
		list, err := resolver.DiscoverWireless("", 2*time.Second)
		if err != nil {
			c.SendJsonErr(err.Error())
			return
		}
		c.SendJsonOk(gin.H{"list": list, "adb": resolver.ADBPath(), "count": len(list)})
	}))

	g.POST("/android/wireless/pair", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Addr string `json:"addr"`
			Code string `json:"code"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		out, err := androidResolver().PairWireless(req.Addr, req.Code)
		if err != nil {
			c.SendJsonErr(err.Error() + "\n" + out)
			return
		}
		c.SendJsonOk(gin.H{"output": out, "paired": true})
	}))

	g.POST("/android/wireless/connect", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Addr string `json:"addr"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		out, err := androidResolver().ConnectWireless(req.Addr)
		if err != nil {
			c.SendJsonErr(err.Error() + "\n" + out)
			return
		}
		c.SendJsonOk(gin.H{"output": out, "connected": true})
	}))

	g.POST("/android/wireless/disconnect", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Addr string `json:"addr"`
		}
		_ = c.ShouldBindJSON(&req)
		out, err := androidResolver().DisconnectWireless(req.Addr)
		if err != nil {
			c.SendJsonErr(err.Error() + "\n" + out)
			return
		}
		c.SendJsonOk(gin.H{"output": out, "disconnected": true})
	}))

	// 二维码配对：面板出码，手机/模拟器扫码后自动配对 + 连接（流程见 wirelessqr.go）
	g.POST("/android/wireless/qr/start", define_api.WrapHandler(func(c *define_api.BasicContext) {
		status, err := startQRPair()
		if err != nil {
			c.SendJsonErr(err)
			return
		}
		c.SendJsonOk(status)
	}))

	g.GET("/android/wireless/qr/status", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(qrPairSnapshot())
	}))

	g.POST("/android/wireless/qr/stop", define_api.WrapHandler(func(c *define_api.BasicContext) {
		c.SendJsonOk(stopQRPair())
	}))

	g.GET("/android/list", define_api.WrapHandler(func(c *define_api.BasicContext) {
		resolver := androidResolver()
		list, tool, err := resolver.ListAVDs()
		if err == nil {
			c.SendJsonOk(gin.H{"list": list, "engine": "emulator", "toolPath": tool})
			return
		}
		// 没有 SDK emulator 就退回 flutter emulators
		bin := csy_flutter_util.BinPath(envValue)
		out, ferr := (runner{module: "android"}).Run("", bin, "emulators")
		if ferr != nil {
			c.SendJsonErr(err.Error() + "；flutter 也读不到: " + ferr.Error())
			return
		}
		emulators, perr := csy_flutter_util.ParseEmulators(out)
		if perr != nil {
			c.SendJsonErr(perr)
			return
		}
		c.SendJsonOk(gin.H{"list": emulators, "engine": "flutter", "toolPath": bin})
	}))

	g.POST("/android/launch", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			ID string `json:"id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.ID = strings.TrimSpace(req.ID)
		if !csy_android_util.ValidAVDName(req.ID) {
			c.SendJsonErr("模拟器 ID 不合法")
			return
		}
		engine, out, err := androidResolver().Launch(req.ID)
		if err != nil {
			c.SendJsonErr(err.Error() + "\n" + out)
			return
		}
		c.SendJsonOk(gin.H{"id": req.ID, "engine": engine, "output": out})
	}))

	g.GET("/android/options", define_api.WrapHandler(func(c *define_api.BasicContext) {
		resolver := androidResolver()
		devices, avd, err := resolver.ListDevices()
		images := resolver.SystemImages()
		data := gin.H{
			"devices":        devices,
			"images":         images,
			"presets":        csy_android_util.BuildPresets(devices, images),
			"avdmanagerPath": avd,
			"sdkRoot":        resolver.SDKRoot(),
		}
		if err != nil {
			data["error"] = err.Error()
		}
		c.SendJsonOk(data)
	}))

	g.POST("/android/create", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Name   string `json:"name"`
			Device string `json:"device"`
			Image  string `json:"image"`
			Force  bool   `json:"force"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		req.Device = strings.TrimSpace(req.Device)
		req.Image = strings.TrimSpace(req.Image)
		if !csy_android_util.ValidAVDName(req.Name) || len(req.Name) > 64 {
			c.SendJsonErr("AVD 名称只能使用字母、数字、点、下划线、横线，且不超过 64 位")
			return
		}
		resolver := androidResolver()
		devices, _, err := resolver.ListDevices()
		if err != nil {
			c.SendJsonErr(err)
			return
		}
		if !csy_android_util.Contains(devices, req.Device) {
			c.SendJsonErr("设备不存在或未安装: " + req.Device)
			return
		}
		if !csy_android_util.Contains(resolver.SystemImages(), req.Image) {
			c.SendJsonErr("系统镜像不存在或未安装: " + req.Image)
			return
		}
		out, err := resolver.Create(req.Name, req.Device, req.Image, req.Force)
		if err != nil {
			c.SendJsonErr("创建模拟器失败: " + err.Error() + "\n" + out)
			return
		}
		c.SendJsonOk(gin.H{"name": req.Name, "device": req.Device, "image": req.Image, "output": out})
	}))

	g.POST("/android/delete", define_api.WrapHandler(func(c *define_api.BasicContext) {
		var req struct {
			Name string `json:"name"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.SendJsonErr("请求 JSON 解析失败: " + err.Error())
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if !csy_android_util.ValidAVDName(req.Name) {
			c.SendJsonErr("AVD 名称不合法")
			return
		}
		out, err := androidResolver().Delete(req.Name)
		if err != nil {
			c.SendJsonErr("删除模拟器失败: " + err.Error() + "\n" + out)
			return
		}
		c.SendJsonOk(gin.H{"deleted": true, "name": req.Name, "output": out})
	}))

	// 远程同步（远端主机管理 + 推/拉任务）
	mountSyncAPI(g)
}
