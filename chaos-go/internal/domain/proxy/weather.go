package proxy

import (
	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/httpclient"
	renv "chaos-go/internal/framework/resp"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"chaos-go/internal/framework/web"
)

const baiduWeatherURL = "https://api.map.baidu.com/weather/v1/"

func GetWeather(c *web.Context) {
	ak := config.GetConfig().Baidu.AK
	if ak == "" {
		renv.Error(c, http.StatusServiceUnavailable, "未配置百度地图 AK，请在服务端 configs/config.yaml 中设置")
		return
	}
	lat, err := strconv.ParseFloat(c.Query("lat"), 64)
	if err != nil {
		renv.Error(c, http.StatusBadRequest, "lat 参数无效")
		return
	}
	lon, err := strconv.ParseFloat(c.Query("lon"), 64)
	if err != nil {
		renv.Error(c, http.StatusBadRequest, "lon 参数无效")
		return
	}
	location := strconv.FormatFloat(lon, 'f', -1, 64) + "," + strconv.FormatFloat(lat, 'f', -1, 64)
	reqURL := baiduWeatherURL + "?location=" + url.QueryEscape(location) + "&data_type=now&ak=" + url.QueryEscape(ak)
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, reqURL, nil)
	if err != nil {
		renv.Error(c, http.StatusInternalServerError, "创建请求失败: "+err.Error())
		return
	}
	resp, err := httpclient.New(0).Do(req)
	if err != nil {
		renv.Error(c, http.StatusBadGateway, "请求百度天气失败: "+err.Error())
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		renv.Error(c, http.StatusInternalServerError, "读取响应失败: "+err.Error())
		return
	}
	if resp.StatusCode != http.StatusOK {
		slog.Warn("百度天气接口返回错误", "statusCode", resp.StatusCode, "body", string(body))
	}

	var raw json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		renv.Success(c, string(body))
		return
	}
	renv.Success(c, raw)
}
