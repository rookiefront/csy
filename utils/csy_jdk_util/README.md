# utils\csy_jdk_util锛坧ackage csy_jdk_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_jdk_util"`

## API 涓€瑙?
```
package csy_jdk_util // import "github.com/front-ck996/csy/utils/csy_jdk_util"

Package csy_jdk_util 本机 JDK 的安装 / 切换小工具：

  - 扫描托管目录、JAVA_HOME、PATH 上的 java，列出已装的 JDK 和版本
  - 从下载地址（zip / tar.gz）或本地压缩包安装到托管目录
  - 切换：返回需要写入的环境变量（JAVA_HOME + PATH 里加 %JAVA_HOME%\bin）

不依赖 gin / 数据库：装到哪、切完写到哪里由调用方决定； 网络下载、解压、版本识别都在这里，方便别的项目复用。

func Use(home string) (env map[string]string, pathDir string, err error)
type Download struct{ ... }
    func Catalog(osName, arch string) []Download
    func FindDownload(list []Download, brand, version string) (Download, bool)
type JDK struct{ ... }
type Manager struct{ ... }
```
