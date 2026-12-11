package csy_file_save_util

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// DefaultSaveMaxBytes 单次请求允许写入的最大内容（20MB）。
const DefaultSaveMaxBytes = 20 << 20

// DefaultSaveTokenHeader 携带 token 的请求头名。
const DefaultSaveTokenHeader = "X-File-Save-Token"

// SaveRequest 前端保存文件的请求体约定。
// dir 是 frontKey 根目录下的相对路径（空表示根目录本身）。
type SaveRequest struct {
	FrontKey  string `json:"frontKey"`
	Dir       string `json:"dir"`
	Name      string `json:"name"`
	Content   string `json:"content"`
	Overwrite *bool  `json:"overwrite"`
}

// SaveResult 写入成功后 data 里的内容。
type SaveResult struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Created bool   `json:"created"`
}

// SaveOptions 保存接口配置。
type SaveOptions struct {
	// Token 请求头 token，必须精确匹配；为空则接口直接禁用（503）。
	Token string
	// TokenHeader 默认 X-File-Save-Token。
	TokenHeader string
	// MaxBytes 内容上限，默认 DefaultSaveMaxBytes。
	MaxBytes int64
	// ResolveRoot 由 frontKey 找到允许写入的根目录（配置文件 / 项目表都行），
	// 找不到时返回错误说明（中文）。
	ResolveRoot func(frontKey string) (string, error)
	// Audit 写入成功后的回调（记日志用），可选。
	Audit func(frontKey, dir, name, path string, size int64)
}

// NewSaveHandler 生成文件保存接口（POST）。响应统一 {code,msg,data}：
// 200 写入成功，data={path,size,created}；400 参数非法；401 token 不对；
// 403 路径越界 / frontKey 无权限；409 文件已存在；413 内容过大。
// 返回 http.HandlerFunc，net/http 与 gin 都能直接挂。
func NewSaveHandler(opts SaveOptions) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if opts.ResolveRoot == nil {
			writeSaveJSON(w, http.StatusInternalServerError, "服务端未配置根目录解析")
			return
		}
		token := strings.TrimSpace(opts.Token)
		if token == "" {
			writeSaveJSON(w, http.StatusServiceUnavailable, "服务端未配置保存 token")
			return
		}
		header := strings.TrimSpace(opts.TokenHeader)
		if header == "" {
			header = DefaultSaveTokenHeader
		}
		got := strings.TrimSpace(r.Header.Get(header))
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeSaveJSON(w, http.StatusUnauthorized, "token 校验失败")
			return
		}

		maxBytes := opts.MaxBytes
		if maxBytes <= 0 {
			maxBytes = DefaultSaveMaxBytes
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
		if err != nil {
			writeSaveJSON(w, http.StatusRequestEntityTooLarge, "请求体过大或读取失败")
			return
		}
		var req SaveRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeSaveJSON(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
			return
		}

		root, err := opts.ResolveRoot(strings.TrimSpace(req.FrontKey))
		if err != nil {
			writeSaveJSON(w, http.StatusBadRequest, err.Error())
			return
		}
		overwrite := true
		if req.Overwrite != nil {
			overwrite = *req.Overwrite
		}
		path, size, created, err := SaveUnderRoot(root, req.Dir, req.Name, req.Content, overwrite)
		if err != nil {
			switch {
			case errors.Is(err, ErrOutsideRoot):
				writeSaveJSON(w, http.StatusForbidden, err.Error())
			case errors.Is(err, ErrExists):
				writeSaveJSON(w, http.StatusConflict, err.Error())
			case errors.Is(err, ErrInvalidInput):
				writeSaveJSON(w, http.StatusBadRequest, err.Error())
			default:
				writeSaveJSON(w, http.StatusInternalServerError, err.Error())
			}
			return
		}
		if opts.Audit != nil {
			opts.Audit(strings.TrimSpace(req.FrontKey), strings.TrimSpace(req.Dir), strings.TrimSpace(req.Name), path, size)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 200,
			"msg":  "ok",
			"data": SaveResult{Path: path, Size: size, Created: created},
		})
	}
}

func writeSaveJSON(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": status, "msg": msg})
}
