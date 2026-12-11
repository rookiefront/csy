# gin_middleware锛坧ackage gin_middleware锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/gin_middleware"`

## API 涓€瑙?
```
package gin_middleware // import "github.com/front-ck996/csy/gin_middleware"

func Cors(config ...*CorsConfig) gin.HandlerFunc
func CorsAllowAll() gin.HandlerFunc
func CorsWithCredentials(allowCredentials bool) gin.HandlerFunc
func CorsWithOrigins(origins string) gin.HandlerFunc
func CustomMultiUserBasicAuth(getPassWord GetDynamicPasswordFunc) gin.HandlerFunc
func SwaggerHandler(config SwaggerConfig) gin.HandlerFunc
type CorsConfig struct{ ... }
    func DefaultCorsConfig() *CorsConfig
type GetDynamicPasswordFunc func(username string) (password string, exists bool)
type SwaggerConfig struct{ ... }
```
