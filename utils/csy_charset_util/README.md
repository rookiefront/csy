# utils\csy_charset_util锛坧ackage csy_charset_util锛?
> 鏈枃浠剁敱 tool/gen_pkg_readmes.ps1 鑷姩鐢熸垚锛坓o doc 杈撳嚭锛夛紱瀵煎嚭 API 鍙樺寲鍚庨噸鏂拌繍琛岃鑴氭湰銆?> 鐢ㄦ硶鎬昏瑙佸寘鏂囨。涓庝笅鏂?API 鍒楄〃锛涙墜鍐欒ˉ鍏呰鐪嬫棤鈥滆嚜鍔ㄧ敓鎴愨€濇爣璁扮殑 README銆?
瀵煎叆锛歚import "github.com/front-ck996/csy/utils/csy_charset_util"`

## API 涓€瑙?
```
package csy_charset_util // import "github.com/front-ck996/csy/utils/csy_charset_util"

func Big5ToUtf8(s []byte) ([]byte, error)
func ConvCharsetToUtf8(content []byte) (string, error)
func ConvertOrRaw(data []byte, convertFunc func([]byte) ([]byte, error)) []byte
func ConvertToUtf8(content []byte, fromCharset string) (string, error)
func GbkToUtf8(s []byte) ([]byte, error)
func GbkToUtf8String(s []byte) (string, error)
func HZGB2312ToUtf8(s []byte) ([]byte, error)
func MustConvert(data []byte, convertFunc func([]byte) ([]byte, error)) []byte
func NewGbkToUtf8Reader(r io.Reader) io.Reader
func NewGbkToUtf8Writer(w io.Writer) io.Writer
func NewUtf8ToGbkReader(r io.Reader) io.Reader
func NewUtf8ToGbkWriter(w io.Writer) io.Writer
func QuickDetect(content []byte) (string, error)
func Utf8ToBig5(s []byte) ([]byte, error)
func Utf8ToGbk(s []byte) ([]byte, error)
func Utf8ToGbkString(s string) ([]byte, error)
func Utf8ToHZGB2312(s []byte) ([]byte, error)
```
