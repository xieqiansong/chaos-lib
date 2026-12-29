package finance

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"chaos-go/internal/framework/httpx"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

var impErrRules = []httpx.ErrRule{
	{Err: ErrDBUnavailable, Status: http.StatusInternalServerError, Msg: "数据库不可用"},
}

// registerImportRoutes 注册账单导入路由。
func registerImportRoutes(rg *web.RouterGroup) {
	g := rg.Group("/finance-import")
	g.POST("/importBills", importBillsAction)
	g.POST("/importBill", importBillAction)
}

func importBillsAction(c *web.Context) {
	if err := c.Request.ParseMultipartForm(50 << 20); err != nil {
		renv.Error(c, http.StatusBadRequest, "解析上传表单失败，请使用 multipart/form-data 上传")
		return
	}
	source := strings.TrimSpace(c.Request.FormValue("source"))
	if source == "" {
		source = SourceWechat
	}
	if !importValidSource(source) {
		renv.Error(c, http.StatusBadRequest, "source 必须是 微信 / 支付宝 / 京东 / QQ钱包 / 工商银行 / 建设银行 / 贵州农商 / 招商银行 / 成都农商银行")
		return
	}
	// 银行流水必选绑定账户（表单字段 accountId）
	var bankAccountID *int
	if v := strings.TrimSpace(c.Request.FormValue("accountId")); v != "" {
		if id, err := strconv.Atoi(v); err == nil && id > 0 {
			bankAccountID = &id
		}
	}
	var files []*multipart.FileHeader
	if c.Request.MultipartForm != nil {
		files = c.Request.MultipartForm.File["files"]
	}
	if len(files) == 0 {
		renv.Error(c, http.StatusBadRequest, "请至少选择一个文件")
		return
	}
	uploads := make([]importUpload, 0, len(files))
	for _, fh := range files {
		up := importUpload{Filename: fh.Filename}
		f, err := fh.Open()
		if err != nil {
			up.ReadErr = err
			uploads = append(uploads, up)
			continue
		}
		data, readErr := io.ReadAll(f)
		_ = f.Close()
		if readErr != nil {
			up.ReadErr = readErr
		} else {
			up.Content = data
		}
		uploads = append(uploads, up)
	}
	result := importBatch(c.Request.Context(), uploads, source, bankAccountID)
	renv.Success(c, result)
}

func importBillAction(c *web.Context) {
	if err := c.Request.ParseMultipartForm(50 << 20); err != nil {
		renv.Error(c, http.StatusBadRequest, "解析上传表单失败，请使用 multipart/form-data 上传")
		return
	}
	source := strings.TrimSpace(c.Request.FormValue("source"))
	if source == "" {
		source = SourceWechat
	}
	if !importValidSource(source) {
		renv.Error(c, http.StatusBadRequest, "source 必须是 微信 / 支付宝 / 京东 / QQ钱包 / 工商银行 / 建设银行 / 贵州农商 / 招商银行 / 成都农商银行")
		return
	}
	// 银行流水必选绑定账户（表单字段 accountId）
	var bankAccountID *int
	if v := strings.TrimSpace(c.Request.FormValue("accountId")); v != "" {
		if id, err := strconv.Atoi(v); err == nil && id > 0 {
			bankAccountID = &id
		}
	}
	prevBankID := importBankAccountID
	importBankAccountID = bankAccountID
	defer func() { importBankAccountID = prevBankID }()

	var files []*multipart.FileHeader
	if c.Request.MultipartForm != nil {
		files = c.Request.MultipartForm.File["file"]
	}
	if len(files) == 0 {
		renv.Error(c, http.StatusBadRequest, "请上传账单文件")
		return
	}

	fh := files[0]
	f, err := fh.Open()
	if err != nil {
		renv.Error(c, http.StatusBadRequest, "读取上传文件失败")
		return
	}
	data, readErr := io.ReadAll(f)
	_ = f.Close()
	if readErr != nil {
		renv.Error(c, http.StatusBadRequest, "读取上传文件失败")
		return
	}

	result, err := importOne(c.Request.Context(), data, fh.Filename, source)
	if err != nil {
		var bad *importBadRequestError
		if errors.As(err, &bad) {
			renv.Error(c, http.StatusBadRequest, bad.Error())
			return
		}
		httpx.MapError(c, err, impErrRules)
		return
	}
	renv.Success(c, result)
}
