# common_handle\store锛坧ackage store锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/common_handle/store"`

## API 涓€瑙?
```
package store // import "github.com/front-ck996/csy/common_handle/store"

func Get[T any](s Store, key string) T
func GetAll[T any](s Store) []T
func GetAllKey(s Store) []string
func Remove(s Store, key string) error
func Set(s Store, key string, value interface{}) error
type Store struct{ ... }
    func NewStore(init StoreInit) (Store, error)
type StoreInit struct{ ... }
```
