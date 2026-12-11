# utils\csy_env_util锛坧ackage csy_env_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_env_util"`

## API 涓€瑙?
```
package csy_env_util // import "github.com/front-ck996/csy/utils/csy_env_util"

Package csy_env_util 本机环境变量的小工具：

  - 读取 Windows 的「系统变量 / 用户变量」（含 Path 拆分），只读不写
  - 把「进程环境变量 + 业务库里的变量」合并成子进程用的环境（后者覆盖前者）
  - 变量名校验

业务库里怎么存（SQLite / 文件 / 内存）不归这里管：只要求实现 MapProvider。

func CommandEnv(p MapProvider) []string
func ValidName(name string) bool
func Value(p MapProvider, key, fallback string) string
type MapProvider interface{ ... }
type Pair struct{ ... }
    func ReadWindowsEnvVars() (system, user []Pair, err error)
    func SplitPathVars(list []Pair, separator string) (paths []string, rest []Pair)
```
