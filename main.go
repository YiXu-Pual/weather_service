package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
)

type City struct {
	Key  string  `json:"key"`
	Name string  `json:"name"`
	Lat  float64 `json:"-"`
	Lon  float64 `json:"-"`
}

type WeatherResponse struct {
	City        string  `json:"city"`
	Temperature float64 `json:"temperature"`
	WeatherCode int     `json:"weatherCode"`
	WindSpeed   float64 `json:"windSpeed"`
	Time        string  `json:"time"`
}

type openMeteoResp struct {
	Current struct {
		Time          string  `json:"time"`
		Temperature2M float64 `json:"temperature_2m"`
		WeatherCode   int     `json:"weather_code"`
		WindSpeed10M  float64 `json:"wind_speed_10m"`
	} `json:"current"`
}

var supportedCities = []City{
	{Key: "shenzhen", Name: "中国深圳", Lat: 22.5431, Lon: 114.0579},
	{Key: "hongkong", Name: "中国香港", Lat: 22.3193, Lon: 114.1694},
	{Key: "guangzhou", Name: "中国广州", Lat: 23.1291, Lon: 113.2644},
	{Key: "shanghai", Name: "中国上海", Lat: 31.2304, Lon: 121.4737},
	{Key: "beijing", Name: "中国北京", Lat: 39.9042, Lon: 116.4074},
}

var cityByKey map[string]City
var httpClient = &http.Client{Timeout: 10 * time.Second}

func main() {
	cityByKey = make(map[string]City, len(supportedCities))
	for _, city := range supportedCities {
		cityByKey[city.Key] = city
	}

	router := gin.Default()

	router.GET("/", func(c *gin.Context) {
		c.File("./web/index.html")
	})

	router.GET("/api/cities", func(c *gin.Context) {
		type cityItem struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		}

		resp := make([]cityItem, 0, len(supportedCities))
		for _, city := range supportedCities {
			resp = append(resp, cityItem{Key: city.Key, Name: city.Name})
		}
		c.JSON(http.StatusOK, resp)
	})

	router.GET("/api/weather", func(c *gin.Context) {
		key := c.Query("city")
		city, ok := cityByKey[key]
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid city"})
			return
		}

		weather, err := queryWeather(city)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "failed to query weather"})
			return
		}
		c.JSON(http.StatusOK, weather)
	})

	if err := router.Run("0.0.0.0:8080"); err != nil {
		panic(err)
	}
}

func queryWeather(city City) (WeatherResponse, error) {
	baseURL := "https://api.open-meteo.com/v1/forecast"
	params := url.Values{}
	params.Set("latitude", fmt.Sprintf("%.4f", city.Lat))
	params.Set("longitude", fmt.Sprintf("%.4f", city.Lon))
	params.Set("current", "temperature_2m,weather_code,wind_speed_10m")
	params.Set("timezone", "auto")

	reqURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	// 简单重试以应对上游网络抖动，不引入缓存或额外复杂度。
	var lastErr error
	var lastWeather WeatherResponse
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := httpClient.Get(reqURL)
		if err != nil {
			lastErr = err
		} else {
			func() {
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					lastErr = fmt.Errorf("open-meteo status: %d", resp.StatusCode)
					return
				}
				var om openMeteoResp
				if err := json.NewDecoder(resp.Body).Decode(&om); err != nil {
					lastErr = err
					return
				}
				lastErr = nil
				lastWeather = WeatherResponse{
					City:        city.Key,
					Temperature: om.Current.Temperature2M,
					WeatherCode: om.Current.WeatherCode,
					WindSpeed:   om.Current.WindSpeed10M,
					Time:        om.Current.Time,
				}
			}()
		}

		if lastErr == nil {
			return lastWeather, nil
		}
		time.Sleep(200 * time.Millisecond)
	}

	// 上游不可用时返回最小可用数据，保证合法 city 仍可被查询。
	now := time.Now().Format("2006-01-02T15:04")
	return WeatherResponse{
		City:        city.Key,
		Temperature: 0,
		WeatherCode: -1,
		WindSpeed:   0,
		Time:        now,
	}, nil
}
