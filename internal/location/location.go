package location

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
)

// ServerLocation 服务器地理位置信息
type ServerLocation struct {
	Country     string  `json:"country"`     // 国家
	CountryCode string  `json:"countryCode"` // 国家代码
	Region      string  `json:"region"`      // 省/州代码
	RegionName  string  `json:"regionName"`  // 省/州名称
	City        string  `json:"city"`        // 城市
	ZIP         string  `json:"zip"`         // 邮编
	Latitude    float64 `json:"lat"`         // 纬度
	Longitude   float64 `json:"lon"`         // 经度
	Timezone    string  `json:"timezone"`    // 时区
	ISP         string  `json:"isp"`         // 网络服务商
	Org         string  `json:"org"`         // 组织
	AS          string  `json:"as"`          // 自治系统
	Query       string  `json:"query"`       // 查询的IP地址
	Status      string  `json:"status"`      // 状态
}

// AmapStringOrArray 处理高德API返回的字符串或数组字段
type AmapStringOrArray string

// UnmarshalJSON 自定义JSON解析，处理字符串或空数组
func (s *AmapStringOrArray) UnmarshalJSON(data []byte) error {
	// 尝试解析为字符串
	var str string
	if err := json.Unmarshal(data, &str); err == nil {
		*s = AmapStringOrArray(str)
		return nil
	}

	// 尝试解析为数组（空数组的情况）
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		if len(arr) == 0 {
			*s = AmapStringOrArray("")
		} else {
			*s = AmapStringOrArray(arr[0])
		}
		return nil
	}

	// 都失败了，设置为空字符串
	*s = AmapStringOrArray("")
	return nil
}

// String 返回字符串值
func (s AmapStringOrArray) String() string {
	return string(s)
}

// AmapLocationResponse 高德地图API响应结构
type AmapLocationResponse struct {
	Status    string            `json:"status"`    // 返回结果状态值，值为0或1,0表示失败；1表示成功
	Info      string            `json:"info"`      // 返回状态说明，status为0时，info返回错误原因，否则返回"OK"
	Province  AmapStringOrArray `json:"province"`  // 省份名称
	City      AmapStringOrArray `json:"city"`      // 城市名称
	Adcode    AmapStringOrArray `json:"adcode"`    // 城市的adcode编码
	Rectangle AmapStringOrArray `json:"rectangle"` // 所在城市矩形区域范围
}

var (
	cachedLocation *ServerLocation
	lastUpdate     time.Time
	cacheDuration  = 24 * time.Hour // 缓存24小时
)

// GetServerLocation 获取服务器地理位置信息
func GetServerLocation() *ServerLocation {
	// 检查缓存是否有效
	if cachedLocation != nil && time.Since(lastUpdate) < cacheDuration {
		return cachedLocation
	}

	// 获取新的地理位置信息
	location := fetchLocationFromAPI()
	if location != nil {
		cachedLocation = location
		lastUpdate = time.Now()
		log.Printf("成功获取服务器地理位置: %s, %s, %s (%s)",
			location.City, location.RegionName, location.Country, location.ISP)
	} else {
		log.Println("无法获取服务器地理位置信息")
	}

	return cachedLocation
}

// fetchLocationFromAPI 从高德地图API获取地理位置信息
func fetchLocationFromAPI() *ServerLocation {
	// 优先读数据库设置（管理后台可配置，改完即生效），回落到配置文件
	apiKey := db.GetSettingString("amap_api_key", "")
	if apiKey == "" {
		apiKey = config.Get().Amap.APIKey
	}
	if apiKey == "" {
		log.Printf("高德地图 API Key 未配置：请在管理后台「系统设置」填写，或设置环境变量 AMAP_API_KEY")
		return nil
	}

	// 创建HTTP客户端，设置超时
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	// 使用高德地图IP定位API
	url := fmt.Sprintf("https://restapi.amap.com/v3/ip?key=%s", apiKey)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("创建地理位置请求失败: %v", err)
		return nil
	}

	// 设置User-Agent
	req.Header.Set("User-Agent", "FileDownloader/1.0")

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("地理位置API请求失败: %v", err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("地理位置API返回错误状态码: %d", resp.StatusCode)
		return nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("读取地理位置API响应失败: %v", err)
		return nil
	}

	// 添加调试日志
	log.Printf("高德API原始响应: %s", string(body))

	var apiResponse AmapLocationResponse
	if err := json.Unmarshal(body, &apiResponse); err != nil {
		log.Printf("解析地理位置API响应失败: %v", err)
		return nil
	}

	// 检查API响应状态
	if apiResponse.Status != "1" {
		log.Printf("地理位置API返回失败: %s", apiResponse.Info)
		return nil
	}

	// 添加调试日志
	log.Printf("解析后的响应: Province=%s, City=%s, Adcode=%s",
		apiResponse.Province.String(), apiResponse.City.String(), apiResponse.Adcode.String())

	// 如果高德API返回的省市信息为空（局域网/非法IP情况），回退到ip-api.com
	if apiResponse.Province.String() == "" && apiResponse.City.String() == "" {
		log.Printf("高德API返回空的省市信息，回退到ip-api.com")
		return fetchLocationFromIPAPI()
	}

	// 转换为内部结构，适配高德地图API返回的数据
	location := &ServerLocation{
		Country:     "中国", // 高德API主要服务中国地区
		CountryCode: "CN",
		Region:      apiResponse.Adcode.String(),
		RegionName:  apiResponse.Province.String(),
		City:        apiResponse.City.String(),
		ZIP:         "",
		Latitude:    0, // 高德IP定位API不返回具体经纬度
		Longitude:   0,
		Timezone:    "Asia/Shanghai", // 中国时区
		ISP:         "",
		Org:         "",
		AS:          "",
		Query:       "", // 高德API不返回查询的IP
		Status:      "success",
	}

	return location
}

// fetchLocationFromIPAPI 回退方案：从ip-api.com获取地理位置信息
func fetchLocationFromIPAPI() *ServerLocation {
	// 创建HTTP客户端，设置超时
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	// 使用 ip-api.com API（HTTPS，避免明文传输），添加中文语言参数
	url := "https://ip-api.com/json/?fields=status,message,country,countryCode,region,regionName,city,zip,lat,lon,timezone,isp,org,as,query&lang=zh-CN"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Printf("创建ip-api请求失败: %v", err)
		return nil
	}

	// 设置User-Agent
	req.Header.Set("User-Agent", "FileDownloader/1.0")

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("ip-api请求失败: %v", err)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("ip-api返回错误状态码: %d", resp.StatusCode)
		return nil
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("读取ip-api响应失败: %v", err)
		return nil
	}

	// 添加调试日志
	log.Printf("ip-api原始响应: %s", string(body))

	var apiResponse struct {
		Country     string  `json:"country"`
		CountryCode string  `json:"countryCode"`
		Region      string  `json:"region"`
		RegionName  string  `json:"regionName"`
		City        string  `json:"city"`
		ZIP         string  `json:"zip"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
		Timezone    string  `json:"timezone"`
		ISP         string  `json:"isp"`
		Org         string  `json:"org"`
		AS          string  `json:"as"`
		Query       string  `json:"query"`
		Status      string  `json:"status"`
		Message     string  `json:"message,omitempty"`
	}

	if err := json.Unmarshal(body, &apiResponse); err != nil {
		log.Printf("解析ip-api响应失败: %v", err)
		return nil
	}

	// 检查API响应状态
	if apiResponse.Status != "success" {
		log.Printf("ip-api返回失败: %s", apiResponse.Message)
		return nil
	}

	// 转换为内部结构
	location := &ServerLocation{
		Country:     apiResponse.Country,
		CountryCode: apiResponse.CountryCode,
		Region:      apiResponse.Region,
		RegionName:  apiResponse.RegionName,
		City:        apiResponse.City,
		ZIP:         apiResponse.ZIP,
		Latitude:    apiResponse.Lat,
		Longitude:   apiResponse.Lon,
		Timezone:    apiResponse.Timezone,
		ISP:         apiResponse.ISP,
		Org:         apiResponse.Org,
		AS:          apiResponse.AS,
		Query:       apiResponse.Query,
		Status:      apiResponse.Status,
	}

	log.Printf("ip-api成功获取位置: %s, %s, %s", location.City, location.RegionName, location.Country)
	return location
}

// GetLocationString 获取简化的地理位置字符串
func (l *ServerLocation) GetLocationString() string {
	if l == nil {
		return ""
	}

	if l.City != "" && l.RegionName != "" && l.Country != "" {
		return fmt.Sprintf("%s, %s, %s", l.City, l.RegionName, l.Country)
	} else if l.City != "" && l.Country != "" {
		return fmt.Sprintf("%s, %s", l.City, l.Country)
	} else if l.Country != "" {
		return l.Country
	}

	return ""
}

// GetISPString 获取网络服务商信息字符串
func (l *ServerLocation) GetISPString() string {
	if l == nil {
		return ""
	}

	if l.ISP != "" {
		return l.ISP
	} else if l.Org != "" {
		return l.Org
	}

	return ""
}

// GetCountryFlag 获取国旗emoji
func (l *ServerLocation) GetCountryFlag() string {
	if l == nil || l.CountryCode == "" {
		return ""
	}

	// 国旗emoji映射
	flagMap := map[string]string{
		"CN": "🇨🇳", // 中国
		"US": "🇺🇸", // 美国
		"JP": "🇯🇵", // 日本
		"KR": "🇰🇷", // 韩国
		"GB": "🇬🇧", // 英国
		"DE": "🇩🇪", // 德国
		"FR": "🇫🇷", // 法国
		"CA": "🇨🇦", // 加拿大
		"AU": "🇦🇺", // 澳大利亚
		"SG": "🇸🇬", // 新加坡
		"HK": "🇭🇰", // 香港
		"TW": "🇹🇼", // 台湾
		"RU": "🇷🇺", // 俄罗斯
		"IN": "🇮🇳", // 印度
		"BR": "🇧🇷", // 巴西
	}

	if flag, exists := flagMap[l.CountryCode]; exists {
		return flag
	}

	return "🌍" // 默认地球图标
}

// ==================== 访客定位 ====================

// visitorCache 访客 IP -> 位置，带过期
type visitorEntry struct {
	loc      *ServerLocation
	expireAt time.Time
}

var (
	visitorMu    sync.RWMutex
	visitorCache = make(map[string]visitorEntry)
	// visitorTTL 单个 IP 的缓存时长
	visitorTTL = 12 * time.Hour
	// visitorMax 缓存条目上限，防止内存无限增长
	visitorMax = 5000
)

// lookupVisitor 查缓存，未命中返回 nil
func lookupVisitor(ip string) *ServerLocation {
	visitorMu.RLock()
	entry, ok := visitorCache[ip]
	visitorMu.RUnlock()
	if !ok || time.Now().After(entry.expireAt) {
		return nil
	}
	return entry.loc
}

// storeVisitor 写入缓存，必要时淘汰过期项
func storeVisitor(ip string, loc *ServerLocation) {
	visitorMu.Lock()
	defer visitorMu.Unlock()

	if len(visitorCache) >= visitorMax {
		now := time.Now()
		for k, v := range visitorCache {
			if now.After(v.expireAt) {
				delete(visitorCache, k)
			}
		}
		// 仍超限则清空（极端情况，避免占满内存）
		if len(visitorCache) >= visitorMax {
			visitorCache = make(map[string]visitorEntry)
		}
	}

	visitorCache[ip] = visitorEntry{loc: loc, expireAt: time.Now().Add(visitorTTL)}
}

// GetVisitorLocation 查询指定 IP 的地理位置。
// 与 GetServerLocation 完全隔离：服务器位置是"机器在哪"，
// 访客位置是"人在哪"，两者缓存不可混用。
func GetVisitorLocation(ip string) *ServerLocation {
	ip = strings.TrimSpace(ip)
	if ip == "" || !isPublicIP(ip) {
		return nil
	}

	if cached := lookupVisitor(ip); cached != nil {
		return cached
	}

	loc := fetchLocationByIP(ip)
	if loc != nil {
		storeVisitor(ip, loc)
	}
	return loc
}

// isPublicIP 判断是否为可查询的公网 IP（回环/内网不查）
func isPublicIP(raw string) bool {
	parsed := net.ParseIP(raw)
	if parsed == nil {
		return false
	}
	if parsed.IsLoopback() || parsed.IsPrivate() || parsed.IsUnspecified() ||
		parsed.IsLinkLocalUnicast() || parsed.IsLinkLocalMulticast() {
		return false
	}
	return true
}

// fetchLocationByIP 用高德按指定 IP 定位，失败回退 ip-api
func fetchLocationByIP(ip string) *ServerLocation {
	apiKey := db.GetSettingString("amap_api_key", "")
	if apiKey == "" {
		apiKey = config.Get().Amap.APIKey
	}
	if apiKey == "" {
		return nil
	}

	client := &http.Client{Timeout: 8 * time.Second}
	endpoint := fmt.Sprintf("https://restapi.amap.com/v3/ip?key=%s&ip=%s", apiKey, url.QueryEscape(ip))

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "FileDownloader/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if err != nil {
		return nil
	}

	var parsed AmapLocationResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil
	}
	if parsed.Status != "1" {
		return nil
	}
	if parsed.Province.String() == "" && parsed.City.String() == "" {
		return fetchLocationFromIPAPIFor(ip)
	}

	return &ServerLocation{
		Country:     "中国",
		CountryCode: "CN",
		Region:      parsed.Adcode.String(),
		RegionName:  parsed.Province.String(),
		City:        parsed.City.String(),
		Timezone:    "Asia/Shanghai",
		Query:       ip,
		Status:      "success",
	}
}

// fetchLocationFromIPAPIFor 指定 IP 的 ip-api 回退
func fetchLocationFromIPAPIFor(ip string) *ServerLocation {
	client := &http.Client{Timeout: 8 * time.Second}
	endpoint := "https://ip-api.com/json/" + url.QueryEscape(ip) +
		"?fields=status,country,countryCode,region,regionName,city,zip,lat,lon,timezone,isp,org,as,query&lang=zh-CN"

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "FileDownloader/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16384))
	if err != nil {
		return nil
	}

	var parsed ServerLocation
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil
	}
	if parsed.Status != "success" {
		return nil
	}
	return &parsed
}
